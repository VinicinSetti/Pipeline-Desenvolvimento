package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS
var ErrNotFound = errors.New("registro não encontrado")
var ErrConflict = errors.New("operação incompatível com o estado atual")

type Store struct {
	DB        *sql.DB
	ProjectID string
}
type scanner interface{ Scan(...any) error }
type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func Open(ctx context.Context, path, repo, branch, name string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: path}
	q := u.Query()
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Set("_txlock", "immediate")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{DB: db}
	sum := sha256.Sum256([]byte(repo))
	s.ProjectID = "PROJECT-" + hex.EncodeToString(sum[:8])
	if err = s.migrate(ctx); err == nil {
		_, err = db.ExecContext(ctx, `INSERT INTO projects(id,name,repository_path,default_branch,created_at) VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, s.ProjectID, name, repo, branch, time.Now().UTC())
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	var existing string
	if err = db.QueryRowContext(ctx, `SELECT id FROM projects WHERE id<>? LIMIT 1`, s.ProjectID).Scan(&existing); err == nil {
		db.Close()
		return nil, errors.New("banco já pertence a outro repositório; use outro database.path")
	} else if !errors.Is(err, sql.ErrNoRows) {
		db.Close()
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.DB.Close() }

// Check diagnoses an existing database without creating it or applying migrations.
func Check(ctx context.Context, path, repo string) error {
	u := url.URL{Scheme: "file", Path: path}
	q := u.Query()
	q.Set("mode", "ro")
	q.Add("_pragma", "query_only(1)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var actual string
	if err = db.QueryRowContext(ctx, `SELECT repository_path FROM projects LIMIT 1`).Scan(&actual); err != nil {
		return err
	}
	if actual != repo {
		return errors.New("banco pertence a outro repositório")
	}
	return db.PingContext(ctx)
}
func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(version TEXT PRIMARY KEY,applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		var count int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE version=?`, entry.Name()).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		b, e := migrations.ReadFile("migrations/" + entry.Name())
		if e != nil {
			return e
		}
		if _, err = tx.ExecContext(ctx, string(b)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES(?,?)`, entry.Name(), time.Now().UTC()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func decodeTask(row scanner) (tasks.Task, error) {
	var b string
	var t tasks.Task
	err := row.Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	err = json.Unmarshal([]byte(b), &t)
	return t, err
}
func decodeExecution(row scanner) (tasks.Execution, error) {
	var b string
	var e tasks.Execution
	err := row.Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	if err != nil {
		return e, err
	}
	err = json.Unmarshal([]byte(b), &e)
	return e, err
}
func getTask(ctx context.Context, q queryer, id string) (tasks.Task, error) {
	return decodeTask(q.QueryRowContext(ctx, `SELECT data FROM tasks WHERE id=?`, id))
}
func latest(ctx context.Context, q queryer, id string) (tasks.Execution, error) {
	return decodeExecution(q.QueryRowContext(ctx, `SELECT data FROM executions WHERE task_id=? ORDER BY attempt DESC LIMIT 1`, id))
}
func saveTask(ctx context.Context, tx *sql.Tx, t *tasks.Task) error {
	t.UpdatedAt = time.Now().UTC()
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	a, _ := json.Marshal(t.AcceptanceCriteria)
	_, err = tx.ExecContext(ctx, `INSERT INTO tasks(id,project_id,title,description,status,priority,acceptance_criteria,max_retries,dispatched,created_at,updated_at,data) VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET status=excluded.status,dispatched=excluded.dispatched,updated_at=excluded.updated_at,data=excluded.data`, t.ID, t.ProjectID, t.Title, t.Description, t.Status, t.Priority, string(a), t.MaxRetries, t.Dispatched, t.CreatedAt, t.UpdatedAt, string(b))
	return err
}
func saveExecution(ctx context.Context, tx *sql.Tx, e *tasks.Execution) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO executions(id,task_id,worker_id,status,attempt,base_commit,branch,worktree_path,started_at,finished_at,exit_code,error_message,data) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET status=excluded.status,base_commit=excluded.base_commit,branch=excluded.branch,worktree_path=excluded.worktree_path,finished_at=excluded.finished_at,exit_code=excluded.exit_code,error_message=excluded.error_message,data=excluded.data`, e.ID, e.TaskID, e.WorkerID, e.Status, e.Attempt, e.BaseCommit, e.Branch, e.WorktreePath, e.StartedAt, e.FinishedAt, e.ExitCode, e.Error, string(b))
	return err
}
func event(ctx context.Context, tx *sql.Tx, t tasks.Task, executionID, kind string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var eid any
	if executionID != "" {
		eid = executionID
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(project_id,task_id,execution_id,event_type,payload,created_at) VALUES(?,?,?,?,?,?)`, t.ProjectID, t.ID, eid, kind, string(b), time.Now().UTC())
	return err
}
func (s *Store) Transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
func setStatus(t *tasks.Task, to tasks.Status) error {
	if err := tasks.Transition(t.Status, to); err != nil {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	t.Status = to
	return nil
}
