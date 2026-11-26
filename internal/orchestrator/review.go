package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	gitrepo "github.com/viniciussetti/multi-agent-pipeline/internal/git"
	"github.com/viniciussetti/multi-agent-pipeline/internal/logs"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

func (s *Service) Merge(ctx context.Context, op storage.Operation) (mergeErr error) {
	s.mu.Lock()
	s.merging[op.TaskID] = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.merging, op.TaskID); s.mu.Unlock() }()
	t, err := s.Store.Task(ctx, op.TaskID)
	if err != nil {
		return err
	}
	e, err := s.Store.Latest(ctx, t.ID)
	if err != nil {
		return err
	}
	defer func() {
		if mergeErr != nil {
			s.Event("INTEGRATION_FAILED", t, e, mergeErr)
		}
	}()
	if t.Status != tasks.Review || !e.Approved {
		return storage.ErrConflict
	}
	lock, err := s.Git.Lock(ctx, "pipeline-integration")
	if err != nil {
		return err
	}
	defer gitrepo.Unlock(lock)
	dir := filepath.Join(s.Config.Logging.Directory, e.ID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "integration-"+op.ID+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	writer := logs.NewWriter(f, s.Config.Logging.MaxBytes)
	defer writer.Flush()
	validate := func(path string) error { _, err := s.Validate(ctx, path, writer); return err }
	commit := e.IntegratedCommit
	if commit == "" {
		commit, err = s.Git.PrepareIntegration(ctx, e, s.Config.Execution.AllowCommits, validate)
		if err != nil {
			return err
		}
		// Durable integration intent permits safe recovery if Git succeeds before SQLite is updated.
		if err = s.Store.Integrated(ctx, t.ID, e.ID, commit); err != nil {
			return err
		}
	}
	if !s.Git.Contains(ctx, commit) {
		if err = s.Git.ApplyIntegration(ctx, commit); err != nil {
			return err
		}
	}
	if !s.Git.Contains(ctx, commit) {
		return errors.New("commit integrado não encontrado no destino")
	}
	if err = validate(s.Git.Path); err != nil {
		return err
	}
	if err = s.Git.Clean(ctx); err != nil {
		return err
	}
	if err = s.Git.SealTask(ctx, e, commit); err != nil {
		return err
	}
	if err = s.Store.Done(ctx, t.ID, commit); err != nil {
		return err
	}
	if err = s.Git.Remove(ctx, e); err != nil {
		s.Event("WORKTREE_PRESERVED", t, e, err)
	}
	return nil
}
