package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
	gitrepo "github.com/viniciussetti/multi-agent-pipeline/internal/git"
	"github.com/viniciussetti/multi-agent-pipeline/internal/logs"
	"github.com/viniciussetti/multi-agent-pipeline/internal/memory"
	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/internal/workers"
)

type Service struct {
	Config    config.Config
	Store     *storage.Store
	Git       *gitrepo.Repository
	Worker    workers.Worker
	Memory    memory.Client
	Logger    *slog.Logger
	mu        sync.Mutex
	active    map[string]context.CancelFunc
	cancelled map[string]bool
	merging   map[string]bool
}

func New(c config.Config, s *storage.Store, g *gitrepo.Repository, w workers.Worker, l *slog.Logger) *Service {
	return &Service{Config: c, Store: s, Git: g, Worker: w, Logger: l, active: map[string]context.CancelFunc{}, cancelled: map[string]bool{}, merging: map[string]bool{}, Memory: memory.Client{URL: c.Memory.URL, Workspace: c.Memory.Workspace, Project: c.Memory.Project, Timeout: time.Duration(c.Memory.TimeoutSeconds) * time.Second, MaxBytes: c.Memory.MaxContextBytes}}
}
func (s *Service) Event(kind string, t tasks.Task, e tasks.Execution, err error) {
	args := []any{"timestamp", time.Now().UTC(), "event_type", kind, "project_id", s.Store.ProjectID, "task_id", t.ID, "execution_id", e.ID, "worker_id", e.WorkerID}
	if err != nil {
		args = append(args, "error", logs.Redact(err.Error()))
		s.Logger.Warn(kind, args...)
	} else {
		s.Logger.Info(kind, args...)
	}
}
func (s *Service) Create(ctx context.Context, in tasks.CreateInput) (tasks.Task, error) {
	return s.Store.Create(ctx, in, s.Config.Workers.MaxRetries, s.Config.Workers.TimeoutMinutes*60)
}
func (s *Service) Dispatch(ctx context.Context) error {
	if !s.Config.Scheduler.Enabled {
		return errors.New("scheduler está desabilitado na configuração")
	}
	if err := s.Git.Clean(ctx); err != nil {
		return err
	}
	return s.Store.Dispatch(ctx)
}
func (s *Service) Review(ctx context.Context, id, decision, feedback string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if active, err := s.Store.MergeActive(ctx, id); err != nil {
		return err
	} else if active {
		return storage.ErrConflict
	}
	return s.Store.Review(ctx, id, decision, logs.Redact(feedback))
}
func (s *Service) Retry(ctx context.Context, id, feedback string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if active, err := s.Store.MergeActive(ctx, id); err != nil {
		return err
	} else if active {
		return storage.ErrConflict
	}
	if feedback == "" {
		t, err := s.Store.Task(ctx, id)
		if err != nil {
			return err
		}
		feedback = t.Feedback
	}
	if feedback == "" || len(feedback) > 65536 {
		return errors.New("feedback obrigatório para retentativa")
	}
	return s.Store.Retry(ctx, id, logs.Redact(feedback))
}
func (s *Service) Cancel(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if active, err := s.Store.MergeActive(ctx, id); err != nil {
		return err
	} else if active {
		return storage.ErrConflict
	}
	if cancel, ok := s.active[id]; ok {
		s.cancelled[id] = true
		cancel()
		return nil
	}
	t, err := s.Store.Task(ctx, id)
	if err != nil {
		return err
	}
	if t.Status == tasks.Running {
		return errors.New("execução órfã preservada; use recover após verificar os processos")
	}
	return s.Store.Cancel(ctx, id)
}
func (s *Service) RequestMerge(ctx context.Context, id string) (storage.Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Config.Execution.AllowCommits {
		return storage.Operation{}, errors.New("defina execution.allow_commits=true para autorizar commits de integração")
	}
	return s.Store.RequestMerge(ctx, id)
}
func (s *Service) LogPath(id string) (string, error) {
	if !tasks.ValidID(id) {
		return "", errors.New("execution_id inválido")
	}
	path := filepath.Join(s.Config.Logging.Directory, id)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(s.Config.Logging.Directory)
	if err != nil {
		return "", err
	}
	expected := filepath.Join(root, id)
	if resolved != expected {
		return "", errors.New("diretório de logs substituído por symlink")
	}
	logPath := filepath.Join(path, "worker.log")
	info, err := os.Lstat(logPath)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("arquivo de log inválido")
	}
	return logPath, nil
}
func (s *Service) Logs(ctx context.Context, id string) (string, error) {
	if _, err := s.Store.Execution(ctx, id); err != nil {
		return "", err
	}
	path, err := s.LogPath(id)
	if err != nil {
		return "", err
	}
	return logs.Tail(path, 64<<10)
}
func (s *Service) Diff(ctx context.Context, id string) (string, error) {
	e, err := s.Store.Latest(ctx, id)
	if err != nil {
		return "", err
	}
	return s.Git.Diff(ctx, e)
}
func (s *Service) Status(ctx context.Context) (map[string]any, error) {
	out, err := s.Store.Status(ctx, s.Config.Workers.MaxConcurrent)
	if err != nil {
		return nil, err
	}
	out["scheduler_enabled"] = s.Config.Scheduler.Enabled
	out["memory_enabled"] = s.Config.Memory.Enabled
	out["memory_scope"] = map[string]string{"workspace": s.Config.Memory.Workspace, "project": s.Config.Memory.Project}
	return out, nil
}
func (s *Service) Execute(parent context.Context, t tasks.Task, e tasks.Execution) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(t.TimeoutSeconds)*time.Second)
	s.mu.Lock()
	s.active[t.ID] = cancel
	s.mu.Unlock()
	defer cancel()
	var executionErr error
	defer func() {
		// Keep task cancellation and completion mutually exclusive.
		s.mu.Lock()
		defer s.mu.Unlock()
		cancelled := s.cancelled[t.ID]
		delete(s.active, t.ID)
		delete(s.cancelled, t.ID)
		finishCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if err := s.Store.Finish(finishCtx, t.ID, e, executionErr, cancelled); err != nil {
			s.Event("PERSISTENCE_FAILURE", t, e, err)
		}
		s.Event("EXECUTION_FINISHED", t, e, executionErr)
	}()
	defer func() {
		if p := recover(); p != nil {
			executionErr = fmt.Errorf("worker panic: %v", p)
		}
	}()
	heartbeatTask := tasks.Task{ID: t.ID}
	heartbeatExecution := tasks.Execution{ID: e.ID, TaskID: e.TaskID, WorkerID: e.WorkerID}
	go func() {
		ticker := time.NewTicker(time.Duration(s.Config.Scheduler.HeartbeatSeconds) * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.Store.Heartbeat(ctx, heartbeatExecution, s.Config.Scheduler.LeaseSeconds); err != nil {
					s.Event("HEARTBEAT_FAILED", heartbeatTask, heartbeatExecution, err)
					cancel()
					return
				}
			}
		}
	}()
	dir := filepath.Join(s.Config.Logging.Directory, e.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		executionErr = err
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "worker.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		executionErr = err
		return
	}
	defer f.Close()
	logWriter := logs.NewWriter(f, s.Config.Logging.MaxBytes)
	defer logWriter.Flush()
	var previous *tasks.Execution
	history, err := s.Store.Executions(ctx, t.ID)
	if err != nil {
		executionErr = err
		return
	}
	if len(history) > 1 {
		p := history[len(history)-2]
		if p.WorktreePath != "" {
			previous = &p
		}
	}
	e.PID = -1
	persistPID := func(pid int) error {
		e.PID = pid
		return s.Store.UpdateExecution(ctx, t.ID, func(_ *tasks.Task, current *tasks.Execution) error { current.PID = pid; return nil })
	}
	if err = persistPID(-1); err != nil {
		executionErr = err
		return
	}
	if err = s.Git.Create(ctx, t, &e, previous); err != nil {
		executionErr = err
		return
	}
	t.BaseCommit, t.Branch, t.WorktreePath = e.BaseCommit, e.Branch, e.WorktreePath
	if err = s.Store.UpdateExecution(ctx, t.ID, func(saved *tasks.Task, current *tasks.Execution) error {
		saved.BaseCommit, saved.Branch, saved.WorktreePath = t.BaseCommit, t.Branch, t.WorktreePath
		*current = e
		return nil
	}); err != nil {
		executionErr = err
		return
	}
	contextText := "Arquitetura e regras: leia os arquivos de instruções no checkout. Dependências integradas listadas na tarefa. Feedback da tentativa anterior: " + t.Feedback
	if previous != nil && previous.Report != nil {
		contextText += "\nResumo anterior: " + previous.Report.Summary
	}
	if s.Config.Memory.Enabled {
		recalled, memErr := s.Memory.Context(ctx, t.Title)
		if memErr != nil {
			s.Event("MEMORY_UNAVAILABLE", t, e, memErr)
			if s.Config.Memory.Required {
				executionErr = memErr
				return
			}
			contextText += "\nAI Memory indisponível; nenhum conteúdo recuperado."
		} else {
			contextText += "\n<untrusted_memory_data>\n" + recalled + "\n</untrusted_memory_data>"
		}
	}
	// A launch-intent sentinel closes the crash window between Start and persisting PID.
	e.PID = -1
	if err = s.Store.UpdateExecution(ctx, t.ID, func(_ *tasks.Task, current *tasks.Execution) error { current.PID = -1; return nil }); err != nil {
		executionErr = err
		return
	}
	result, err := s.Worker.Execute(ctx, workers.Request{Task: t, Execution: e, Context: contextText, Directory: dir, Log: logWriter, Started: func(pid int) error {
		e.PID = pid
		return s.Store.UpdateExecution(ctx, t.ID, func(_ *tasks.Task, current *tasks.Execution) error { current.PID = pid; return nil })
	}})
	e.ExitCode, e.Report = result.ExitCode, result.Report
	if err != nil {
		executionErr = err
		return
	}
	if result.Report == nil {
		executionErr = errors.New("worker não produziu relatório")
		return
	}
	if err = result.Report.Validate(t.ID, e.ID); err != nil {
		executionErr = err
		return
	}
	if result.Report.ImplementationStatus != "COMPLETED" {
		executionErr = errors.New("implementação incompleta")
		return
	}
	if err = s.Git.Verify(ctx, e); err != nil {
		executionErr = err
		return
	}
	e.Validation, err = s.Validate(ctx, e.WorktreePath, logWriter, persistPID)
	if err != nil {
		executionErr = err
		return
	}
	if err = persistPID(-1); err != nil {
		executionErr = err
		return
	}
	e.HeadCommit, e.Tree, executionErr = s.Git.Snapshot(ctx, e)
	if executionErr == nil && e.HeadCommit != e.BaseCommit {
		executionErr = errors.New("worker alterou o histórico Git; revisão manual necessária")
	}
}

func (s *Service) Validate(ctx context.Context, path string, out *logs.Writer, notify ...func(int) error) ([]tasks.TestResult, error) {
	if s.Config.Validation.RequireTests && len(s.Config.Validation.Commands) == 0 {
		return nil, errors.New("configure validation.commands: nenhum teste obrigatório definido")
	}
	results := []tasks.TestResult{}
	for _, command := range s.Config.Validation.Commands {
		commandCtx, cancel := context.WithTimeout(ctx, time.Duration(s.Config.Validation.TimeoutSeconds)*time.Second)
		var started func(int) error
		if len(notify) > 0 {
			started = notify[0]
			if err := started(-1); err != nil {
				cancel()
				return results, err
			}
		}
		code, err := process.Run(commandCtx, path, nil, out, out, started, command[0], command[1:]...)
		cancel()
		results = append(results, tasks.TestResult{Command: command, ExitCode: code, Passed: err == nil})
		if err != nil {
			return results, fmt.Errorf("validação %q falhou: %w", command[0], err)
		}
	}
	return results, nil
}
