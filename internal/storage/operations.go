package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

type Operation struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Status    string `json:"status"`
	Error     string `json:"error_message"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func operation(row scanner) (Operation, error) {
	var o Operation
	err := row.Scan(&o.ID, &o.TaskID, &o.Status, &o.Error, &o.CreatedAt, &o.UpdatedAt)
	if err == sql.ErrNoRows {
		err = ErrNotFound
	}
	return o, err
}
func (s *Store) Operation(ctx context.Context, id string) (Operation, error) {
	return operation(s.DB.QueryRowContext(ctx, `SELECT * FROM operations WHERE id=?`, id))
}
func (s *Store) Operations(ctx context.Context, taskID string) ([]Operation, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT * FROM operations WHERE task_id=? ORDER BY created_at DESC LIMIT 50`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Operation{}
	for rows.Next() {
		op, err := operation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, op)
	}
	return result, rows.Err()
}
func (s *Store) RunningMerges(ctx context.Context) ([]Operation, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT * FROM operations WHERE status='RUNNING' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Operation{}
	for rows.Next() {
		op, err := operation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, op)
	}
	return result, rows.Err()
}
func (s *Store) RequestMerge(ctx context.Context, id string) (Operation, error) {
	var o Operation
	err := s.Transaction(ctx, func(tx *sql.Tx) error {
		t, err := getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		e, err := latest(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.Status != tasks.Review || !e.Approved {
			return ErrConflict
		}
		o, err = operation(tx.QueryRowContext(ctx, `SELECT * FROM operations WHERE task_id=? AND status IN ('QUEUED','RUNNING')`, id))
		if err == nil {
			return nil
		}
		if err != ErrNotFound {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		o = Operation{ID: tasks.ID("MERGE"), TaskID: id, Status: "QUEUED", CreatedAt: now, UpdatedAt: now}
		if _, err = tx.ExecContext(ctx, `INSERT INTO operations VALUES(?,?,?,'',?,?)`, o.ID, id, o.Status, now, now); err != nil {
			return err
		}
		return event(ctx, tx, t, e.ID, "INTEGRATION_REQUESTED", o)
	})
	return o, err
}
func (s *Store) ClaimMerge(ctx context.Context) (Operation, error) {
	var o Operation
	err := s.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		var running int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM operations WHERE status='RUNNING'`).Scan(&running); err != nil {
			return err
		}
		if running > 0 {
			return ErrNotFound
		}
		o, err = operation(tx.QueryRowContext(ctx, `SELECT * FROM operations WHERE status='QUEUED' ORDER BY created_at LIMIT 1`))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE operations SET status='RUNNING',updated_at=? WHERE id=? AND status='QUEUED'`, time.Now().UTC().Format(time.RFC3339Nano), o.ID)
		o.Status = "RUNNING"
		return err
	})
	return o, err
}
func (s *Store) FinishMerge(ctx context.Context, id string, opErr error) error {
	status, message := "DONE", ""
	if opErr != nil {
		status, message = "FAILED", opErr.Error()
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE operations SET status=?,error_message=?,updated_at=? WHERE id=?`, status, message, time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}

// Interrupted merges remain RUNNING until an operator confirms every child stopped.
func (s *Store) RunningMerge(ctx context.Context, taskID string) (Operation, error) {
	return operation(s.DB.QueryRowContext(ctx, `SELECT * FROM operations WHERE task_id=? AND status='RUNNING'`, taskID))
}
func (s *Store) MergeActive(ctx context.Context, id string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM operations WHERE task_id=? AND status IN ('QUEUED','RUNNING')`, id).Scan(&n)
	return n > 0, err
}
