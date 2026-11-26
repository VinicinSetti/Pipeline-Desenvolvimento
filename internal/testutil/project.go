// Package testutil builds disposable repositories; no production code imports it.
package testutil

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
	gitrepo "github.com/viniciussetti/multi-agent-pipeline/internal/git"
	"github.com/viniciussetti/multi-agent-pipeline/internal/orchestrator"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/internal/workers"
)

func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	value, err := gitrepo.Run(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func Repository(t *testing.T) *gitrepo.Repository {
	t.Helper()
	path := t.TempDir()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	path = resolved
	Git(t, path, "init", "--initial-branch=main")
	Git(t, path, "config", "user.name", "Pipeline Tests")
	Git(t, path, "config", "user.email", "pipeline-tests@example.invalid")
	if err = os.WriteFile(filepath.Join(path, ".gitignore"), []byte(".pipeline/\npipeline.yaml\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(path, "shared.txt"), []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	Git(t, path, "add", ".")
	Git(t, path, "commit", "-m", "fixture")
	r, err := gitrepo.Open(context.Background(), path, filepath.Join(path, ".pipeline", "worktrees"), "main")
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func Service(t *testing.T, w workers.Worker) *orchestrator.Service {
	t.Helper()
	r := Repository(t)
	c := config.Default()
	c.Project.Repository = r.Path
	c.Project.Branch = "main"
	c.Execution.Worktrees = r.Root
	c.Execution.AllowCommits = true
	c.Database.Path = filepath.Join(r.Path, ".pipeline", "db.sqlite")
	c.Logging.Directory = filepath.Join(r.Path, ".pipeline", "logs")
	c.Memory.Enabled = false
	c.Validation.RequireTests = false
	c.Scheduler.PollSeconds = 1
	c.Scheduler.HeartbeatSeconds = 1
	c.Scheduler.LeaseSeconds = 6
	s, err := storage.Open(context.Background(), c.Database.Path, r.Path, "main", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return orchestrator.New(c, s, r, w, slog.New(slog.NewTextHandler(io.Discard, nil)))
}
func Create(t *testing.T, s *orchestrator.Service, title string, deps ...string) tasks.Task {
	t.Helper()
	task, err := s.Create(context.Background(), tasks.CreateInput{Title: title, Description: "Implement " + title, Dependencies: deps, AcceptanceCriteria: []string{"changes verified"}})
	if err != nil {
		t.Fatal(err)
	}
	return task
}
func Report(r workers.Request) *tasks.Report {
	return &tasks.Report{TaskID: r.Task.ID, ExecutionID: r.Execution.ID, Summary: "implemented", ImplementationStatus: "COMPLETED", ModifiedFiles: []string{r.Task.ID + ".txt"}, TestsExecuted: []string{}, Issues: []string{}, Recommendations: []string{}}
}

type MockWorker struct {
	Run func(context.Context, workers.Request) (workers.Result, error)
}

func (m MockWorker) Execute(ctx context.Context, r workers.Request) (workers.Result, error) {
	return m.Run(ctx, r)
}
