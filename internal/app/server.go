package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/api"
	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
	gitrepo "github.com/viniciussetti/multi-agent-pipeline/internal/git"
	"github.com/viniciussetti/multi-agent-pipeline/internal/orchestrator"
	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/scheduler"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/workers"
)

func Start(ctx context.Context, c config.Config, errOut io.Writer) error {
	if err := c.Validate(); err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.Logging.Level)); err != nil {
		return err
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler = slog.NewJSONHandler(errOut, opts)
	if c.Logging.Format == "text" {
		handler = slog.NewTextHandler(errOut, opts)
	}
	logger := slog.New(handler)
	probeCtx, cancel := boundedContext(ctx)
	repo, err := gitrepo.Open(probeCtx, c.Project.Repository, c.Execution.Worktrees, c.Project.Branch)
	cancel()
	if err != nil {
		return err
	}
	lockCtx, unlockCtx := boundedContext(ctx)
	lock, err := repo.Lock(lockCtx, "pipeline-server")
	unlockCtx()
	if err != nil {
		return err
	}
	defer gitrepo.Unlock(lock)
	store, err := storage.Open(ctx, c.Database.Path, repo.Path, repo.Target, c.Pipeline.Name)
	if err != nil {
		return err
	}
	defer store.Close()
	if err = os.MkdirAll(c.Logging.Directory, 0700); err != nil {
		return err
	}
	token, err := api.Token(c.API.TokenFile, false)
	if err != nil {
		return err
	}
	worker, err := newWorker(ctx, c, repo.Path)
	if err != nil {
		return err
	}
	service := orchestrator.New(c, store, repo, worker, logger)
	if c.Memory.Enabled {
		if _, err = service.Memory.Context(ctx, "pipeline startup diagnostic"); err != nil {
			if c.Memory.Required {
				return err
			}
			logger.Warn("AI Memory indisponível; tarefas conservam contexto obrigatório", "error", err)
		}
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(c.API.Host, fmt.Sprint(c.API.Port)))
	if err != nil {
		return err
	}
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	server := &http.Server{Handler: api.Handler(service, token), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	apiDone := make(chan error, 1)
	schedulerDone := make(chan error, 1)
	go func() { apiDone <- server.Serve(listener) }()
	go func() { schedulerDone <- (scheduler.Scheduler{Service: service}).Run(runCtx) }()
	logger.Info("pipeline iniciado", "address", listener.Addr(), "project_id", store.ProjectID, "workers", c.Workers.MaxConcurrent)
	var runErr error
	schedulerStopped := false
	select {
	case <-ctx.Done():
	case runErr = <-apiDone:
		if errors.Is(runErr, http.ErrServerClosed) {
			runErr = nil
		}
	case runErr = <-schedulerDone:
		schedulerStopped = true
	}
	stop()
	shutdownCtx, finish := context.WithTimeout(context.Background(), 15*time.Second)
	defer finish()
	if err = server.Shutdown(shutdownCtx); err != nil {
		logger.Warn("HTTP shutdown", "error", err)
	}
	if !schedulerStopped {
		select {
		case err = <-schedulerDone:
			if runErr == nil {
				runErr = err
			}
		case <-shutdownCtx.Done():
			return errors.New("shutdown excedeu prazo; leases preservados para reconciliação")
		}
	}
	return runErr
}

// newWorker checks that the configured operator CLI offers every flag the
// pipeline relies on before any task can be leased.
func newWorker(ctx context.Context, c config.Config, dir string) (workers.Worker, error) {
	var help strings.Builder
	name, args, flags := "Codex", []string{"exec", "--help"}, []string{"--sandbox", "--json", "--output-schema", "--output-last-message", "--cd"}
	if c.Workers.Provider == "claude-code" {
		name, args, flags = "Claude Code", []string{"--help"}, []string{"--print", "--model", "--output-format", "--json-schema", "--permission-mode", "--no-session-persistence", "--strict-mcp-config", "--setting-sources", "--settings", "--effort"}
	}
	commandCtx, done := boundedContext(ctx)
	_, err := process.Run(commandCtx, dir, nil, &help, &help, nil, c.Workers.Executable, args...)
	done()
	if err != nil {
		return nil, fmt.Errorf("%s indisponível: %w", name, err)
	}
	for _, flag := range flags {
		if !strings.Contains(help.String(), flag) {
			return nil, fmt.Errorf("%s instalado não oferece %s", name, flag)
		}
	}
	if c.Workers.Provider == "claude-code" {
		return workers.ClaudeWorker{Executable: c.Workers.Executable, Model: c.Workers.Model, Effort: c.Workers.Effort, Sandbox: c.Workers.Sandbox}, nil
	}
	return workers.CodexWorker{Executable: c.Workers.Executable, Sandbox: c.Workers.Sandbox}, nil
}
