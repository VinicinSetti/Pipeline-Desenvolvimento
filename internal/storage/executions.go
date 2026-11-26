package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

func (s *Store) Reserve(ctx context.Context, maxWorkers, leaseSeconds int) (tasks.Task, tasks.Execution, error) {
	var t tasks.Task
	var e tasks.Execution
	err := s.Transaction(ctx, func(tx *sql.Tx) error {
		if err := refresh(ctx, tx, s.ProjectID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM leases`).Scan(&n); err != nil {
			return err
		}
		if n >= maxWorkers {
			return ErrNotFound
		}
		var err error
		t, err = decodeTask(tx.QueryRowContext(ctx, `SELECT data FROM tasks WHERE project_id=? AND status='QUEUED' AND dispatched=1 AND NOT EXISTS(SELECT 1 FROM leases WHERE task_id=tasks.id) ORDER BY priority DESC,created_at,id LIMIT 1`, s.ProjectID))
		if err != nil {
			return err
		}
		worker := ""
		for i := 1; i <= maxWorkers; i++ {
			candidate := fmt.Sprintf("codex-%02d", i)
			if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM leases WHERE worker_id=?`, candidate).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				worker = candidate
				break
			}
		}
		if worker == "" {
			return ErrNotFound
		}
		now := time.Now().UTC()
		if _, err = tx.ExecContext(ctx, `INSERT INTO workers VALUES(?,'codex','BUSY',?) ON CONFLICT(id) DO UPDATE SET status='BUSY',last_heartbeat=excluded.last_heartbeat`, worker, now); err != nil {
			return err
		}
		var attempt int
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(attempt),0)+1 FROM executions WHERE task_id=?`, t.ID).Scan(&attempt); err != nil {
			return err
		}
		e = tasks.Execution{ID: tasks.ID("EXEC"), TaskID: t.ID, WorkerID: worker, Status: "RUNNING", Attempt: attempt, StartedAt: now, ExitCode: -1}
		if err = setStatus(&t, tasks.Running); err != nil {
			return err
		}
		t.AssignedWorker = worker
		if err = saveTask(ctx, tx, &t); err != nil {
			return err
		}
		if err = saveExecution(ctx, tx, &e); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO leases VALUES(?,?,?,?,?,?)`, t.ID, e.ID, worker, now, now, now.Add(time.Duration(leaseSeconds)*time.Second)); err != nil {
			return err
		}
		if err = event(ctx, tx, t, e.ID, "WORKER_ASSIGNED", map[string]any{"worker_id": worker}); err != nil {
			return err
		}
		return event(ctx, tx, t, e.ID, "TASK_STARTED", map[string]any{"worker_id": worker, "attempt": attempt})
	})
	return t, e, err
}
func (s *Store) UpdateExecution(ctx context.Context, id string, fn func(*tasks.Task, *tasks.Execution) error) error {
	return s.Mutate(ctx, id, "EXECUTION_UPDATED", func(_ *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if t.Status != tasks.Running {
			return ErrConflict
		}
		return fn(t, e)
	})
}
func (s *Store) Heartbeat(ctx context.Context, e tasks.Execution, seconds int) error {
	return s.Transaction(ctx, func(tx *sql.Tx) error {
		now := time.Now().UTC()
		res, err := tx.ExecContext(ctx, `UPDATE leases SET heartbeat_at=?,expires_at=? WHERE execution_id=?`, now, now.Add(time.Duration(seconds)*time.Second), e.ID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE workers SET last_heartbeat=? WHERE id=?`, now, e.WorkerID)
		return err
	})
}
func (s *Store) Finish(ctx context.Context, id string, result tasks.Execution, executionError error, cancelled bool) error {
	kind := "TASK_EXECUTION_COMPLETED"
	if executionError != nil {
		kind = "TASK_EXECUTION_FAILED"
	}
	if cancelled {
		kind = "TASK_CANCELLED"
	}
	return s.Mutate(ctx, id, kind, func(tx *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if t.Status != tasks.Running || e.ID != result.ID {
			return ErrConflict
		}
		*e = result
		now := time.Now().UTC()
		e.FinishedAt = &now
		e.Approved = false
		next := tasks.Review
		e.Status = "SUCCEEDED"
		if executionError != nil {
			next = tasks.Failed
			e.Status = "FAILED"
			e.Error = executionError.Error()
		}
		if cancelled {
			next = tasks.Cancelled
			e.Status = "CANCELLED"
		}
		if err := setStatus(t, next); err != nil {
			return err
		}
		if err := release(ctx, tx, *e); err != nil {
			return err
		}
		if next == tasks.Review {
			return event(ctx, tx, *t, e.ID, "REVIEW_REQUESTED", map[string]any{"tree": e.Tree, "head": e.HeadCommit})
		}
		return nil
	})
}
func (s *Store) Active(ctx context.Context) ([]tasks.Execution, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT executions.data FROM executions JOIN leases ON leases.execution_id=executions.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []tasks.Execution{}
	for rows.Next() {
		e, err := decodeExecution(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (s *Store) Integrated(ctx context.Context, id, executionID, commit string) error {
	return s.Mutate(ctx, id, "INTEGRATION_RECORDED", func(_ *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if t.Status != tasks.Review || e.ID != executionID || !e.Approved {
			return ErrConflict
		}
		e.IntegratedCommit = commit
		return nil
	})
}
func (s *Store) Done(ctx context.Context, id, commit string) error {
	return s.Mutate(ctx, id, "TASK_INTEGRATED", func(_ *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if !e.Approved || e.IntegratedCommit != commit || commit == "" {
			return ErrConflict
		}
		return setStatus(t, tasks.Done)
	})
}
func (s *Store) Status(ctx context.Context, max int) (map[string]any, error) {
	counts := map[string]int{}
	for _, status := range []tasks.Status{tasks.Pending, tasks.Blocked, tasks.Queued, tasks.Running, tasks.Review, tasks.Done, tasks.Failed, tasks.Cancelled} {
		counts[string(status)] = 0
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT status,count(*) FROM tasks WHERE project_id=? GROUP BY status`, s.ProjectID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var status string
		var n int
		if err = rows.Scan(&status, &n); err != nil {
			rows.Close()
			return nil, err
		}
		counts[status] = n
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var active int
	if err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM leases`).Scan(&active); err != nil {
		return nil, err
	}
	failureRows, err := s.DB.QueryContext(ctx, `SELECT data FROM tasks WHERE project_id=? AND status='FAILED' ORDER BY updated_at DESC LIMIT 10`, s.ProjectID)
	if err != nil {
		return nil, err
	}
	failures := []tasks.Task{}
	for failureRows.Next() {
		task, e := decodeTask(failureRows)
		if e != nil {
			failureRows.Close()
			return nil, e
		}
		failures = append(failures, task)
	}
	err = failureRows.Err()
	failureRows.Close()
	if err != nil {
		return nil, err
	}
	available := max - active
	if available < 0 {
		available = 0
	}
	merges, err := s.RunningMerges(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"project_id": s.ProjectID, "tasks": counts, "workers_available": available, "active_leases": active, "recent_failures": failures, "running_integrations": merges}, nil
}
func (s *Store) Workers(ctx context.Context, max int) ([]map[string]any, error) {
	out := []map[string]any{}
	seen := map[string]bool{}
	for i := 1; i <= max; i++ {
		id := fmt.Sprintf("codex-%02d", i)
		var status, heartbeat string
		err := s.DB.QueryRowContext(ctx, `SELECT status,last_heartbeat FROM workers WHERE id=?`, id).Scan(&status, &heartbeat)
		if errors.Is(err, sql.ErrNoRows) {
			status = "IDLE"
		} else if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "provider": "codex", "status": status, "last_heartbeat": heartbeat})
		seen[id] = true
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,status,last_heartbeat FROM workers WHERE status='BUSY' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, status, heartbeat string
		if err = rows.Scan(&id, &status, &heartbeat); err != nil {
			return nil, err
		}
		if !seen[id] {
			out = append(out, map[string]any{"id": id, "provider": "codex", "status": status, "last_heartbeat": heartbeat})
		}
	}
	return out, rows.Err()
}
