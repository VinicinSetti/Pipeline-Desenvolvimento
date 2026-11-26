package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

func (s *Store) Create(ctx context.Context, in tasks.CreateInput, maxRetries, timeout int) (tasks.Task, error) {
	if err := in.Validate(); err != nil {
		return tasks.Task{}, err
	}
	if in.TimeoutSeconds > 0 {
		timeout = in.TimeoutSeconds
	}
	now := time.Now().UTC()
	t := tasks.Task{ID: tasks.ID("TASK"), ProjectID: s.ProjectID, Title: in.Title, Description: in.Description, Status: tasks.Pending, Priority: in.Priority, Dependencies: in.Dependencies, AcceptanceCriteria: in.AcceptanceCriteria, MaxRetries: maxRetries, TimeoutSeconds: timeout, CreatedAt: now, UpdatedAt: now}
	err := s.Transaction(ctx, func(tx *sql.Tx) error {
		graph := map[string][]string{t.ID: t.Dependencies}
		rows, err := tx.QueryContext(ctx, `SELECT data FROM tasks WHERE project_id=?`, s.ProjectID)
		if err != nil {
			return err
		}
		for rows.Next() {
			v, e := decodeTask(rows)
			if e != nil {
				rows.Close()
				return e
			}
			graph[v.ID] = v.Dependencies
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if err = tasks.ValidateDAG(graph); err != nil {
			return err
		}
		if err = saveTask(ctx, tx, &t); err != nil {
			return err
		}
		for _, d := range t.Dependencies {
			if _, err = tx.ExecContext(ctx, `INSERT INTO task_dependencies VALUES(?,?)`, t.ID, d); err != nil {
				return err
			}
		}
		return event(ctx, tx, t, "", "TASK_CREATED", map[string]any{"status": t.Status})
	})
	return t, err
}
func (s *Store) Task(ctx context.Context, id string) (tasks.Task, error) {
	return getTask(ctx, s.DB, id)
}
func (s *Store) Execution(ctx context.Context, id string) (tasks.Execution, error) {
	return decodeExecution(s.DB.QueryRowContext(ctx, `SELECT data FROM executions WHERE id=?`, id))
}
func (s *Store) Latest(ctx context.Context, id string) (tasks.Execution, error) {
	return latest(ctx, s.DB, id)
}
func (s *Store) List(ctx context.Context, status tasks.Status, limit, offset int) ([]tasks.Task, error) {
	if limit < 1 || limit > 200 || offset < 0 || (status != "" && !tasks.ValidStatus(status)) {
		return nil, errors.New("filtro/paginação inválidos: limit 1..200, offset >= 0")
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT data FROM tasks WHERE project_id=? AND (?='' OR status=?) ORDER BY priority DESC,created_at,id LIMIT ? OFFSET ?`, s.ProjectID, status, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []tasks.Task{}
	for rows.Next() {
		t, err := decodeTask(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}
func (s *Store) Executions(ctx context.Context, id string) ([]tasks.Execution, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT data FROM executions WHERE task_id=? ORDER BY attempt`, id)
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
func refresh(ctx context.Context, tx *sql.Tx, projectID string) error {
	rows, err := tx.QueryContext(ctx, `SELECT data FROM tasks WHERE project_id=? AND dispatched=1 AND status IN ('PENDING','BLOCKED','QUEUED')`, projectID)
	if err != nil {
		return err
	}
	all := []tasks.Task{}
	for rows.Next() {
		t, e := decodeTask(rows)
		if e != nil {
			rows.Close()
			return e
		}
		all = append(all, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, t := range all {
		var unsatisfied int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM task_dependencies d JOIN tasks t ON t.id=d.depends_on_task_id WHERE d.task_id=? AND t.status<>'DONE'`, t.ID).Scan(&unsatisfied); err != nil {
			return err
		}
		next := tasks.Queued
		if unsatisfied > 0 {
			next = tasks.Blocked
		}
		if t.Status == next {
			continue
		}
		if err = setStatus(&t, next); err != nil {
			return err
		}
		if err = saveTask(ctx, tx, &t); err != nil {
			return err
		}
		kind := "TASK_QUEUED"
		if next == tasks.Blocked {
			kind = "TASK_BLOCKED"
		}
		if err = event(ctx, tx, t, "", kind, map[string]any{"status": next}); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) Dispatch(ctx context.Context) error {
	return s.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET dispatched=1 WHERE project_id=? AND status IN ('PENDING','BLOCKED','QUEUED')`, s.ProjectID); err != nil {
			return err
		}
		// Keep the JSON model synchronized with the indexed flag before refresh.
		rows, err := tx.QueryContext(ctx, `SELECT data FROM tasks WHERE project_id=? AND dispatched=1 AND status IN ('PENDING','BLOCKED','QUEUED')`, s.ProjectID)
		if err != nil {
			return err
		}
		all := []tasks.Task{}
		for rows.Next() {
			t, e := decodeTask(rows)
			if e != nil {
				rows.Close()
				return e
			}
			t.Dispatched = true
			all = append(all, t)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for i := range all {
			if err = saveTask(ctx, tx, &all[i]); err != nil {
				return err
			}
		}
		return refresh(ctx, tx, s.ProjectID)
	})
}

// Mutate locks the task and its latest execution in the same immediate transaction.
func (s *Store) Mutate(ctx context.Context, id, kind string, fn func(*sql.Tx, *tasks.Task, *tasks.Execution) error) error {
	return s.Transaction(ctx, func(tx *sql.Tx) error {
		t, err := getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		e, err := latest(ctx, tx, id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err = fn(tx, &t, &e); err != nil {
			return err
		}
		if err = saveTask(ctx, tx, &t); err != nil {
			return err
		}
		if e.ID != "" {
			if err = saveExecution(ctx, tx, &e); err != nil {
				return err
			}
		}
		return event(ctx, tx, t, e.ID, kind, map[string]any{"status": t.Status, "worker_id": e.WorkerID})
	})
}
func release(ctx context.Context, tx *sql.Tx, e tasks.Execution) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM leases WHERE execution_id=?`, e.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE workers SET status='IDLE',last_heartbeat=? WHERE id=?`, time.Now().UTC(), e.WorkerID)
	return err
}
func (s *Store) Retry(ctx context.Context, id, feedback string) error {
	return s.Mutate(ctx, id, "TASK_RETRIED", func(tx *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if t.Status != tasks.Failed && t.Status != tasks.Review {
			return ErrConflict
		}
		if e.IntegratedCommit != "" {
			return errors.New("integração já iniciada; solicite merge novamente para concluir")
		}
		if t.RetryCount >= t.MaxRetries {
			return errors.New("limite de retentativas atingido; crie uma nova tarefa após intervenção")
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM leases WHERE task_id=?`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return errors.New("execução anterior ainda possui lease; reconciliação necessária")
		}
		if err := setStatus(t, tasks.Queued); err != nil {
			return err
		}
		t.RetryCount++
		t.Feedback = feedback
		t.Dispatched = true
		e.Approved = false
		return nil
	})
}
func (s *Store) Review(ctx context.Context, id, decision, feedback string) error {
	if feedback == "" || len(feedback) > 65536 {
		return errors.New("justificativa obrigatória, máximo 65536 bytes")
	}
	if decision != "APPROVED" && decision != "CHANGES_REQUESTED" && decision != "REJECTED" {
		return errors.New("decisão inválida")
	}
	kind := "REVIEW_REJECTED"
	if decision == "APPROVED" {
		kind = "REVIEW_APPROVED"
	}
	return s.Mutate(ctx, id, kind, func(tx *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if t.Status != tasks.Review || e.ID == "" || e.Status != "SUCCEEDED" || e.IntegratedCommit != "" {
			return ErrConflict
		}
		e.Approved = decision == "APPROVED"
		t.Feedback = feedback
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_reviews VALUES(?,?,?,?,?,?)`, tasks.ID("REVIEW"), t.ID, e.ID, decision, feedback, time.Now().UTC()); err != nil {
			return err
		}
		if decision == "REJECTED" {
			return setStatus(t, tasks.Failed)
		}
		if decision == "CHANGES_REQUESTED" {
			if t.RetryCount >= t.MaxRetries {
				return setStatus(t, tasks.Failed)
			}
			if err := setStatus(t, tasks.Queued); err != nil {
				return err
			}
			t.RetryCount++
			t.Dispatched = true
		}
		return nil
	})
}
func (s *Store) Cancel(ctx context.Context, id string) error {
	return s.Mutate(ctx, id, "TASK_CANCELLED", func(tx *sql.Tx, t *tasks.Task, e *tasks.Execution) error {
		if e.IntegratedCommit != "" {
			return errors.New("integração já iniciada; finalize o gate antes de cancelar")
		}
		if t.Status == tasks.Cancelled {
			return nil
		}
		if t.Status == tasks.Running {
			return errors.New("cancele primeiro o processo ativo")
		}
		return setStatus(t, tasks.Cancelled)
	})
}
