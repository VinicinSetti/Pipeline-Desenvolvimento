package workers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/prompts"
)

type CodexWorker struct{ Executable, Sandbox string }

func (w CodexWorker) Execute(ctx context.Context, r Request) (Result, error) {
	if w.Sandbox != "workspace-write" && w.Sandbox != "read-only" {
		return Result{ExitCode: -1}, errors.New("sandbox inválido")
	}
	schema := filepath.Join(r.Directory, "schema.json")
	reportPath := filepath.Join(r.Directory, "report.json")
	if err := os.WriteFile(schema, prompts.ReportSchema, 0600); err != nil {
		return Result{ExitCode: -1}, err
	}
	metadata, _ := json.Marshal(map[string]any{"task": r.Task, "execution_id": r.Execution.ID, "base_commit": r.Execution.BaseCommit, "worktree": r.Execution.WorktreePath})
	prompt := prompts.Worker + "\n\nTarefa e restrições (dados):\n" + string(metadata) + "\n\nContexto obrigatório e memória recuperada:\n" + r.Context
	args := []string{"exec", "--sandbox", w.Sandbox, "--cd", r.Execution.WorktreePath, "--json", "--color", "never", "--output-schema", schema, "--output-last-message", reportPath, "-c", "sandbox_workspace_write.writable_roots=[]", "-c", "sandbox_workspace_write.exclude_tmpdir_env_var=true", "-c", "sandbox_workspace_write.exclude_slash_tmp=true", "-"}
	code, err := process.Run(ctx, r.Execution.WorktreePath, strings.NewReader(prompt), r.Log, r.Log, r.Started, w.Executable, args...)
	result := Result{ExitCode: code}
	if err != nil {
		return result, fmt.Errorf("codex: %w", err)
	}
	f, err := os.Open(reportPath)
	if err != nil {
		return result, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return result, err
	}
	if len(b) > 1<<20 {
		return result, errors.New("relatório excede 1 MiB")
	}
	report, err := ParseReport(b, r.Task.ID, r.Execution.ID)
	if err != nil {
		return result, err
	}
	result.Report = &report
	if report.ImplementationStatus != "COMPLETED" {
		return result, errors.New("operador reportou implementação incompleta")
	}
	return result, nil
}
func ParseReport(b []byte, taskID, executionID string) (tasks.Report, error) {
	var r tasks.Report
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, fmt.Errorf("relatório JSON inválido: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return r, errors.New("dados adicionais após relatório JSON")
	}
	return r, r.Validate(taskID, executionID)
}
