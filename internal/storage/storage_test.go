package storage

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

func openTest(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path, "/test/repo", "main", "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func create(t *testing.T, s *Store, title string, priority int, deps ...string) tasks.Task {
	t.Helper()
	v, err := s.Create(context.Background(), tasks.CreateInput{Title: title, Description: "implement " + title, Priority: priority, Dependencies: deps, AcceptanceCriteria: []string{"tested"}}, 2, 60)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestPersistencePriorityDependenciesAndReview(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db.sqlite")
	s := openTest(t, path)
	a := create(t, s, "base", 1)
	b := create(t, s, "dependent", 100, a.ID)
	c := create(t, s, "independent", 10)
	if err := s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	task, e, err := s.Reserve(ctx, 1, 60)
	if err != nil || task.ID != c.ID {
		t.Fatalf("priority: %s %v", task.ID, err)
	}
	if _, _, err = s.Reserve(ctx, 1, 60); !errors.Is(err, ErrNotFound) {
		t.Fatal("capacity", err)
	}
	if err = s.Finish(ctx, c.ID, e, nil, false); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(ctx, c.ID)
	if got.Status != tasks.Review {
		t.Fatal("exit 0 must not be DONE", got.Status)
	}
	_, e, err = s.Reserve(ctx, 1, 60)
	if err != nil || e.TaskID != a.ID {
		t.Fatalf("reserve base: %v", err)
	}
	if err = s.Finish(ctx, a.ID, e, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Reserve(ctx, 1, 60); !errors.Is(err, ErrNotFound) {
		t.Fatal("dependency released before review", err)
	}
	if err = s.Review(ctx, a.ID, "APPROVED", "verified"); err != nil {
		t.Fatal(err)
	}
	if err = s.Integrated(ctx, a.ID, e.ID, "commit"); err != nil {
		t.Fatal(err)
	}
	if err = s.Done(ctx, a.ID, "commit"); err != nil {
		t.Fatal(err)
	}
	got, _, err = s.Reserve(ctx, 1, 60)
	if err != nil || got.ID != b.ID {
		t.Fatalf("dependent: %v", err)
	}
	s.Close()
	s2 := openTest(t, path)
	got, err = s2.Task(ctx, b.ID)
	if err != nil || got.Status != tasks.Running {
		t.Fatal(got, err)
	}
	active, err := s2.Active(ctx)
	if err != nil || len(active) != 1 {
		t.Fatal(active, err)
	}
}
func TestAtomicReservationsAcrossConnections(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db.sqlite")
	a := openTest(t, path)
	b := openTest(t, path)
	for i := 0; i < 12; i++ {
		create(t, a, "task", i)
	}
	if err := a.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan tasks.Execution, 30)
	errs := make(chan error, 30)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 0 {
				s = b
			}
			_, e, err := s.Reserve(ctx, 3, 60)
			if err == nil {
				results <- e
			} else if !errors.Is(err, ErrNotFound) {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	seen := map[string]bool{}
	n := 0
	for e := range results {
		if seen[e.TaskID] {
			t.Error("duplicate reservation")
		}
		seen[e.TaskID] = true
		n++
	}
	if n != 3 {
		t.Fatalf("reserved %d, expected 3", n)
	}
}
func TestRetryBudgetAndInvalidDependencies(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, filepath.Join(t.TempDir(), "db"))
	a := create(t, s, "a", 0)
	if _, err := s.Create(ctx, tasks.CreateInput{Title: "bad", Description: "bad", Dependencies: []string{"missing"}, AcceptanceCriteria: []string{"x"}}, 2, 60); err == nil {
		t.Fatal("missing dependency accepted")
	}
	for i := 0; i < 3; i++ {
		if err := s.Dispatch(ctx); err != nil {
			t.Fatal(err)
		}
		_, e, err := s.Reserve(ctx, 3, 60)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Finish(ctx, a.ID, e, errors.New("failed"), false); err != nil {
			t.Fatal(err)
		}
		err = s.Retry(ctx, a.ID, "fix")
		if i < 2 && err != nil {
			t.Fatal(err)
		}
		if i == 2 && err == nil {
			t.Fatal("budget exceeded")
		}
	}
}
