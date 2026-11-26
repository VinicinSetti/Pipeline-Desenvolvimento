package git_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/internal/testutil"
)

func TestIsolationSnapshotsAndIntegration(t *testing.T) {
	ctx := context.Background()
	r := testutil.Repository(t)
	first := tasks.Execution{ID: "EXEC-first"}
	second := tasks.Execution{ID: "EXEC-second"}
	if err := r.Create(ctx, tasks.Task{ID: "TASK-first"}, &first, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.Create(ctx, tasks.Task{ID: "TASK-second"}, &second, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(first.WorktreePath, "first.txt"), []byte("one\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second.WorktreePath, "second.txt"), []byte("two\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(second.WorktreePath, "first.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("worktrees not isolated")
	}
	if _, err := os.Stat(filepath.Join(r.Path, "first.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("main modified")
	}
	for _, e := range []*tasks.Execution{&first, &second} {
		var err error
		e.HeadCommit, e.Tree, err = r.Snapshot(ctx, *e)
		if err != nil {
			t.Fatal(err)
		}
		e.Approved = true
		commit, err := r.PrepareIntegration(ctx, *e, true, func(string) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if err = r.ApplyIntegration(ctx, commit); err != nil {
			t.Fatal(err)
		}
		if !r.Contains(ctx, commit) {
			t.Fatal("commit not integrated")
		}
	}
	for _, name := range []string{"first.txt", "second.txt"} {
		if _, err := os.Stat(filepath.Join(r.Path, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Remove(ctx, first); err == nil {
		t.Fatal("deleted checkout with uncommitted changes")
	}
}
func TestConflictAndReviewedContentProtection(t *testing.T) {
	ctx := context.Background()
	r := testutil.Repository(t)
	e := tasks.Execution{ID: "EXEC-conflict"}
	if err := r.Create(ctx, tasks.Task{ID: "TASK-conflict"}, &e, nil); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(e.WorktreePath, "shared.txt")
	if err := os.WriteFile(file, []byte("worker\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var err error
	e.HeadCommit, e.Tree, err = r.Snapshot(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	e.Approved = true
	if err = os.WriteFile(file, []byte("changed after review\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = r.PrepareIntegration(ctx, e, true, func(string) error { return nil }); err == nil {
		t.Fatal("accepted altered snapshot")
	}
	if err = os.WriteFile(file, []byte("worker\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(r.Path, "shared.txt"), []byte("destination\n"), 0600); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, r.Path, "add", "shared.txt")
	testutil.Git(t, r.Path, "commit", "-m", "advance target")
	before := testutil.Git(t, r.Path, "rev-parse", "HEAD")
	if _, err = r.PrepareIntegration(ctx, e, true, func(string) error { return nil }); err == nil || !strings.Contains(err.Error(), "conflito") {
		t.Fatalf("expected conflict, got %v", err)
	}
	if after := testutil.Git(t, r.Path, "rev-parse", "HEAD"); before != after {
		t.Fatal("destination changed on conflict")
	}
	if _, err = r.PathFor("../outside"); err == nil {
		t.Fatal("path escape accepted")
	}
}
func TestRetryCarriesUncommittedChangesWithoutCommit(t *testing.T) {
	ctx := context.Background()
	r := testutil.Repository(t)
	prev := tasks.Execution{ID: "EXEC-previous"}
	if err := r.Create(ctx, tasks.Task{ID: "TASK-x"}, &prev, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prev.WorktreePath, "new.txt"), []byte("preserved\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(prev.WorktreePath, "shared.txt")); err != nil {
		t.Fatal(err)
	}
	next := tasks.Execution{ID: "EXEC-next"}
	if err := r.Create(ctx, tasks.Task{ID: "TASK-x"}, &next, &prev); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(next.WorktreePath, "new.txt"))
	if err != nil || string(b) != "preserved\n" {
		t.Fatal(string(b), err)
	}
	if _, err = os.Stat(filepath.Join(next.WorktreePath, "shared.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("deletion not carried")
	}
	if next.BaseCommit != prev.BaseCommit {
		t.Fatal("unexpected commit")
	}
}
