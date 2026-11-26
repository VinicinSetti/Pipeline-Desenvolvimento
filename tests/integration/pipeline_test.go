package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/scheduler"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/internal/testutil"
	"github.com/viniciussetti/multi-agent-pipeline/internal/workers"
)

func waitFor(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition timed out")
}
func TestThreeWorkersReviewRetryMergeAndDependency(t *testing.T) {
	started := make(chan string, 10)
	release := make(chan struct{})
	var active, peak atomic.Int32
	w := testutil.MockWorker{Run: func(ctx context.Context, r workers.Request) (workers.Result, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for {
			prev := peak.Load()
			if n <= prev || peak.CompareAndSwap(prev, n) {
				break
			}
		}
		started <- r.Task.ID
		select {
		case <-release:
		case <-ctx.Done():
			return workers.Result{ExitCode: -1}, ctx.Err()
		}
		if err := os.WriteFile(filepath.Join(r.Execution.WorktreePath, r.Task.ID+".txt"), []byte(r.Task.Title+"\n"), 0600); err != nil {
			return workers.Result{}, err
		}
		return workers.Result{Report: testutil.Report(r), ExitCode: 0}, nil
	}}
	s := testutil.Service(t, w)
	s.Config.Validation.RequireTests = true
	s.Config.Validation.Commands = [][]string{{"true"}}
	a := testutil.Create(t, s, "one")
	b := testutil.Create(t, s, "two")
	c := testutil.Create(t, s, "three")
	dependent := testutil.Create(t, s, "after one", a.ID)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- (scheduler.Scheduler{Service: s}).Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(15 * time.Second):
			t.Error("scheduler did not stop")
		}
	})
	if err := s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		select {
		case id := <-started:
			seen[id] = true
		case <-time.After(10 * time.Second):
			t.Fatal("three workers did not start")
		}
	}
	if len(seen) != 3 || peak.Load() != 3 {
		t.Fatalf("workers: %v peak=%d", seen, peak.Load())
	}
	if seen[dependent.ID] {
		t.Fatal("blocked dependency started")
	}
	close(release)
	for _, task := range []tasks.Task{a, b, c} {
		waitFor(t, 10*time.Second, func() bool { got, err := s.Store.Task(ctx, task.ID); return err == nil && got.Status == tasks.Review })
	}
	if err := s.Review(ctx, a.ID, "CHANGES_REQUESTED", "keep the file and improve tests"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		got, err := s.Store.Task(ctx, a.ID)
		return err == nil && got.Status == tasks.Review && got.RetryCount == 1
	})
	history, err := s.Store.Executions(ctx, a.ID)
	if err != nil || len(history) != 2 {
		t.Fatal(history, err)
	}
	if history[0].WorktreePath == history[1].WorktreePath {
		t.Fatal("retry reused checkout")
	}
	if err = s.Review(ctx, a.ID, "APPROVED", "verified requirements and tests"); err != nil {
		t.Fatal(err)
	}
	op, err := s.RequestMerge(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 15*time.Second, func() bool {
		current, e := s.Store.Operation(ctx, op.ID)
		if e == nil && current.Status == "FAILED" {
			t.Fatalf("integration failed: %s", current.Error)
		}
		return e == nil && current.Status == "DONE"
	})
	got, err := s.Store.Task(ctx, a.ID)
	if err != nil || got.Status != tasks.Done {
		t.Fatal(got, err)
	}
	if _, err = os.Stat(filepath.Join(s.Git.Path, a.ID+".txt")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool { got, e := s.Store.Task(ctx, dependent.ID); return e == nil && got.Status == tasks.Review })
	if peak.Load() > 3 {
		t.Fatal("concurrency exceeded")
	}
}
func TestCancellationTimeoutAndRestartReconciliation(t *testing.T) {
	started := make(chan struct{}, 1)
	w := testutil.MockWorker{Run: func(ctx context.Context, r workers.Request) (workers.Result, error) {
		started <- struct{}{}
		<-ctx.Done()
		return workers.Result{ExitCode: -1}, ctx.Err()
	}}
	s := testutil.Service(t, w)
	ctx := context.Background()
	task := testutil.Create(t, s, "cancel")
	if err := s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	task, e, err := s.Store.Reserve(ctx, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { s.Execute(ctx, task, e); close(done) }()
	<-started
	if err = s.Cancel(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	<-done
	got, err := s.Store.Task(ctx, task.ID)
	if err != nil || got.Status != tasks.Cancelled {
		t.Fatal(got, err)
	}
	_ = testutil.Create(t, s, "timeout")
	if err = s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	task, e, err = s.Store.Reserve(ctx, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	task.TimeoutSeconds = 1
	s.Execute(ctx, task, e)
	got, err = s.Store.Task(ctx, task.ID)
	if err != nil || got.Status != tasks.Failed {
		t.Fatal(got, err)
	}
	// A reservation before any launch is safe to fail on restart; launch-intent is quarantined.
	orphan := testutil.Create(t, s, "orphan")
	if err = s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.Store.Reserve(ctx, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got, err = s.Store.Task(ctx, orphan.ID)
	if err != nil || got.Status != tasks.Failed {
		t.Fatal(got, err)
	}
	unknown := testutil.Create(t, s, "unknown process")
	if err = s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.Store.Reserve(ctx, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Store.UpdateExecution(ctx, unknown.ID, func(_ *tasks.Task, e *tasks.Execution) error { e.PID = -1; return nil }); err != nil {
		t.Fatal(err)
	}
	if err = s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got, err = s.Store.Task(ctx, unknown.ID)
	if err != nil || got.Status != tasks.Running {
		t.Fatal("launch intent not quarantined", got, err)
	}
	if err = s.Retry(ctx, unknown.ID, "retry"); err == nil {
		t.Fatal("retried ambiguous execution")
	}
	if err = s.Recover(ctx, unknown.ID, false); err == nil {
		t.Fatal("recovered without confirmation")
	}
	if err = s.Recover(ctx, unknown.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.Retry(ctx, unknown.ID, "verified stopped, fix"); err != nil {
		t.Fatal(err)
	}
	if err = s.Cancel(ctx, unknown.ID); err != nil {
		t.Fatal(err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestInterruptedIntegrationPreservesIntentAndRequiresRecovery(t *testing.T) {
	ctx := context.Background()
	s := testutil.Service(t, testutil.MockWorker{Run: func(_ context.Context, r workers.Request) (workers.Result, error) {
		err := os.WriteFile(filepath.Join(r.Execution.WorktreePath, "feature.txt"), []byte("feature\n"), 0600)
		return workers.Result{Report: testutil.Report(r)}, err
	}})
	task := testutil.Create(t, s, "feature")
	if err := s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	task, e, err := s.Store.Reserve(ctx, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	s.Execute(ctx, task, e)
	if err = s.Review(ctx, task.ID, "APPROVED", "verified"); err != nil {
		t.Fatal(err)
	}
	op, err := s.RequestMerge(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := s.Store.ClaimMerge(ctx)
	if err != nil || claimed.ID != op.ID {
		t.Fatal(claimed, err)
	}
	e, err = s.Store.Latest(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := s.Git.PrepareIntegration(ctx, e, true, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Store.Integrated(ctx, task.ID, e.ID, commit); err != nil {
		t.Fatal(err)
	}
	if err = s.Git.ApplyIntegration(ctx, commit); err != nil {
		t.Fatal(err)
	}
	// Simulate loss between the Git fast-forward and final task/operation persistence.
	if err = s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	quarantined, err := s.Store.Operation(ctx, op.ID)
	if err != nil || quarantined.Status != "RUNNING" {
		t.Fatal(quarantined, err)
	}
	if _, err = s.Store.ClaimMerge(ctx); !errors.Is(err, storage.ErrNotFound) {
		t.Fatal("new merge bypassed quarantine", err)
	}
	if err = s.Retry(ctx, task.ID, "repeat"); err == nil {
		t.Fatal("implementation retry accepted after integration")
	}
	if err = s.Recover(ctx, task.ID, false); err == nil {
		t.Fatal("recovery accepted without confirmation")
	}
	if err = s.Recover(ctx, task.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.Cancel(ctx, task.ID); err == nil {
		t.Fatal("cancellation hid pending integration")
	}
	op2, err := s.RequestMerge(ctx, task.ID)
	if err != nil || op2.ID == op.ID {
		t.Fatal(op2, err)
	}
	if _, err = s.Store.ClaimMerge(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.Merge(ctx, op2); err != nil {
		t.Fatal(err)
	}
	// A second crash may happen after DONE but before the operation is finalized.
	if err = s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.Recover(ctx, task.ID, true); err != nil {
		t.Fatal(err)
	}
	completed, err := s.Store.Operation(ctx, op2.ID)
	if err != nil || completed.Status != "DONE" {
		t.Fatal(completed, err)
	}
	got, err := s.Store.Task(ctx, task.ID)
	if err != nil || got.Status != tasks.Done {
		t.Fatal(got, err)
	}
	final, err := s.Store.Latest(ctx, task.ID)
	if err != nil || final.IntegratedCommit != commit {
		t.Fatal(final, err)
	}
}

func TestValidationProcessIsPersistedAndCancelled(t *testing.T) {
	ctx := context.Background()
	s := testutil.Service(t, testutil.MockWorker{Run: func(_ context.Context, r workers.Request) (workers.Result, error) {
		return workers.Result{Report: testutil.Report(r)}, nil
	}})
	s.Config.Validation.RequireTests = true
	s.Config.Validation.Commands = [][]string{{"sh", "-c", "sleep 30"}}
	task := testutil.Create(t, s, "validation cancellation")
	if err := s.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	task, e, err := s.Store.Reserve(ctx, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { s.Execute(ctx, task, e); close(done) }()
	waitFor(t, 5*time.Second, func() bool { current, err := s.Store.Latest(ctx, task.ID); return err == nil && current.PID > 0 })
	if err = s.Cancel(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("validation process not cancelled")
	}
	got, err := s.Store.Task(ctx, task.ID)
	if err != nil || got.Status != tasks.Cancelled {
		t.Fatal(got, err)
	}
}
