package tasks

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Status string

const (
	Pending   Status = "PENDING"
	Blocked   Status = "BLOCKED"
	Queued    Status = "QUEUED"
	Running   Status = "RUNNING"
	Review    Status = "REVIEW"
	Done      Status = "DONE"
	Failed    Status = "FAILED"
	Cancelled Status = "CANCELLED"
)

var statuses = map[Status]bool{Pending: true, Blocked: true, Queued: true, Running: true, Review: true, Done: true, Failed: true, Cancelled: true}

func ValidStatus(s Status) bool { return statuses[s] }
func Transition(from, to Status) error {
	allowed := map[Status][]Status{
		Pending: {Blocked, Queued, Cancelled}, Blocked: {Queued, Cancelled}, Queued: {Running, Blocked, Cancelled},
		Running: {Review, Failed, Cancelled}, Review: {Done, Queued, Failed, Cancelled}, Failed: {Queued, Cancelled},
	}
	for _, v := range allowed[from] {
		if v == to {
			return nil
		}
	}
	return fmt.Errorf("transição inválida: %s → %s", from, to)
}
func ID(prefix string) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

type Task struct {
	ID                 string    `json:"id"`
	ProjectID          string    `json:"project_id"`
	Title              string    `json:"title"`
	Description        string    `json:"description"`
	Status             Status    `json:"status"`
	Priority           int       `json:"priority"`
	Dependencies       []string  `json:"dependencies"`
	AcceptanceCriteria []string  `json:"acceptance_criteria"`
	AssignedWorker     string    `json:"assigned_worker"`
	Branch             string    `json:"branch"`
	WorktreePath       string    `json:"worktree_path"`
	BaseCommit         string    `json:"base_commit"`
	RetryCount         int       `json:"retry_count"`
	MaxRetries         int       `json:"max_retries"`
	TimeoutSeconds     int       `json:"timeout_seconds"`
	Dispatched         bool      `json:"dispatched"`
	Feedback           string    `json:"feedback"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}
type CreateInput struct {
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	Priority           int      `json:"priority,omitempty"`
	Dependencies       []string `json:"dependencies,omitempty"`
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	TimeoutSeconds     int      `json:"timeout_seconds,omitempty"`
}

func (in CreateInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 500 || strings.TrimSpace(in.Description) == "" || len(in.Description) > 65536 {
		return errors.New("title (1..500) e description (1..65536) obrigatórios")
	}
	if len(in.AcceptanceCriteria) == 0 || len(in.AcceptanceCriteria) > 100 || len(in.Dependencies) > 100 {
		return errors.New("informe 1..100 critérios e no máximo 100 dependências")
	}
	for _, s := range in.AcceptanceCriteria {
		if strings.TrimSpace(s) == "" || len(s) > 4096 {
			return errors.New("critério de aceitação inválido")
		}
	}
	if in.Priority < -1000 || in.Priority > 1000 || in.TimeoutSeconds < 0 || in.TimeoutSeconds > 86400 {
		return errors.New("priority ou timeout_seconds fora dos limites")
	}
	for _, id := range in.Dependencies {
		if !ValidID(id) {
			return errors.New("dependência inválida")
		}
	}
	return nil
}

type Execution struct {
	ID               string       `json:"id"`
	TaskID           string       `json:"task_id"`
	WorkerID         string       `json:"worker_id"`
	Status           string       `json:"status"`
	Attempt          int          `json:"attempt"`
	BaseCommit       string       `json:"base_commit"`
	Branch           string       `json:"branch"`
	WorktreePath     string       `json:"worktree_path"`
	PID              int          `json:"pid"`
	StartedAt        time.Time    `json:"started_at"`
	FinishedAt       *time.Time   `json:"finished_at,omitempty"`
	ExitCode         int          `json:"exit_code"`
	Error            string       `json:"error_message"`
	Report           *Report      `json:"report,omitempty"`
	HeadCommit       string       `json:"head_commit"`
	Tree             string       `json:"tree"`
	Approved         bool         `json:"approved"`
	IntegratedCommit string       `json:"integrated_commit,omitempty"`
	Validation       []TestResult `json:"validation"`
}
type TestResult struct {
	Command  []string `json:"command"`
	ExitCode int      `json:"exit_code"`
	Passed   bool     `json:"passed"`
}
type Report struct {
	TaskID               string   `json:"task_id"`
	ExecutionID          string   `json:"execution_id"`
	Summary              string   `json:"summary"`
	ImplementationStatus string   `json:"implementation_status"`
	ModifiedFiles        []string `json:"modified_files"`
	TestsExecuted        []string `json:"tests_executed"`
	Issues               []string `json:"issues"`
	Recommendations      []string `json:"recommendations"`
}

func (r Report) Validate(taskID, executionID string) error {
	if r.TaskID != taskID || r.ExecutionID != executionID || strings.TrimSpace(r.Summary) == "" || r.ModifiedFiles == nil || r.TestsExecuted == nil || r.Issues == nil || r.Recommendations == nil {
		return errors.New("relatório incompleto ou identificadores divergentes")
	}
	if r.ImplementationStatus != "COMPLETED" && r.ImplementationStatus != "PARTIAL" && r.ImplementationStatus != "FAILED" {
		return errors.New("implementation_status inválido")
	}
	return nil
}

// ValidateDAG also rejects missing vertices, self references and duplicate edges.
func ValidateDAG(graph map[string][]string) error {
	color := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if color[id] == 1 {
			return errors.New("dependência circular")
		}
		if color[id] == 2 {
			return nil
		}
		deps, ok := graph[id]
		if !ok {
			return fmt.Errorf("tarefa inexistente: %s", id)
		}
		color[id] = 1
		seen := map[string]bool{}
		for _, dep := range deps {
			if seen[dep] {
				return errors.New("dependência duplicada")
			}
			seen[dep] = true
			if err := visit(dep); err != nil {
				return err
			}
		}
		color[id] = 2
		return nil
	}
	for id := range graph {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
