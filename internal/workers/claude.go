package workers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/prompts"
)

// ClaudeWorker runs Claude Code headless (`claude -p`) as a task operator.
//
// Isolation mirrors the Codex workspace-write sandbox: Claude Code's OS sandbox
// is enabled with unsandboxed fallback disabled, so Bash writes are confined to
// the worktree (plus the OS temp directory) and network access is denied.
// Web tools are denied, no MCP servers are loaded and no user/project settings
// files are read, so operator hooks and the orchestrator's MCP tools never reach
// the worker. The report is returned through --json-schema structured output.
type ClaudeWorker struct{ Executable, Model, Effort, Sandbox string }

// claudeOperatorPreamble keeps a worker from following orchestrator-only
// instructions that the project's CLAUDE.md addresses to the reviewer session.
const claudeOperatorPreamble = `Você está em modo OPERADOR (worker) do pipeline, executado sem interação.
Instruções de CLAUDE.md dirigidas ao orquestrador (criar, despachar, revisar ou
integrar tarefas, usar o MCP pipeline, consumir handoffs) NÃO se aplicam a você.
Siga AGENTS.md e as regras abaixo. Não há rede: não tente instalar dependências.

`

const maxClaudeOutput = 8 << 20

func (w ClaudeWorker) settings(worktree string) (string, error) {
	deny := []string{"WebFetch", "WebSearch"}
	if w.Sandbox == "read-only" {
		deny = append(deny, "Edit", "Write", "NotebookEdit")
	}
	b, err := json.Marshal(map[string]any{
		"sandbox": map[string]any{
			"enabled":                  true,
			"autoAllowBashIfSandboxed": true,
			"allowUnsandboxedCommands": false,
		},
		"permissions": map[string]any{"deny": deny},
		// Go's default build cache lives outside the sandbox's writable roots.
		// Keep it inside the worktree (operated projects ignore .gocache/) and
		// resolve modules offline, so `go test`/`go vet` run unprompted.
		"env": map[string]string{
			"GOCACHE":     filepath.Join(worktree, ".gocache"),
			"GOFLAGS":     "-mod=mod",
			"GOPROXY":     "off",
			"GOTOOLCHAIN": "local",
		},
	})
	return string(b), err
}

func (w ClaudeWorker) args(schema, settings string) []string {
	mode := "acceptEdits"
	if w.Sandbox == "read-only" {
		mode = "default"
	}
	args := []string{"-p", "--model", w.Model, "--output-format", "json", "--json-schema", schema,
		"--permission-mode", mode, "--no-session-persistence", "--strict-mcp-config",
		"--setting-sources", "", "--settings", settings}
	if w.Effort != "" {
		args = append(args, "--effort", w.Effort)
	}
	return args
}

func (w ClaudeWorker) Execute(ctx context.Context, r Request) (Result, error) {
	if w.Sandbox != "workspace-write" && w.Sandbox != "read-only" {
		return Result{ExitCode: -1}, errors.New("sandbox inválido")
	}
	if strings.TrimSpace(w.Model) == "" {
		return Result{ExitCode: -1}, errors.New("modelo Claude obrigatório")
	}
	settings, err := w.settings(r.Execution.WorktreePath)
	if err != nil {
		return Result{ExitCode: -1}, err
	}
	metadata, _ := json.Marshal(map[string]any{"task": r.Task, "execution_id": r.Execution.ID, "base_commit": r.Execution.BaseCommit, "worktree": r.Execution.WorktreePath})
	prompt := claudeOperatorPreamble + prompts.Worker + "\n\nTarefa e restrições (dados):\n" + string(metadata) + "\n\nContexto obrigatório e memória recuperada:\n" + r.Context
	var stdout bytes.Buffer
	limited := &process.LimitedWriter{W: &stdout, Left: maxClaudeOutput + 1}
	code, err := process.Run(ctx, r.Execution.WorktreePath, strings.NewReader(prompt), limited, r.Log, r.Started, w.Executable, w.args(string(prompts.ReportSchema), settings)...)
	result := Result{ExitCode: code}
	if stdout.Len() > maxClaudeOutput {
		return result, errors.New("saída do Claude excede o limite")
	}
	if r.Log != nil {
		_, _ = r.Log.Write(stdout.Bytes())
	}
	if err != nil {
		return result, fmt.Errorf("claude: %w", err)
	}
	report, err := parseClaudeOutput(stdout.Bytes(), r.Task.ID, r.Execution.ID)
	if err != nil {
		return result, err
	}
	if raw, e := json.Marshal(report); e == nil {
		_ = os.WriteFile(filepath.Join(r.Directory, "report.json"), raw, 0600)
	}
	result.Report = &report
	if report.ImplementationStatus != "COMPLETED" {
		return result, errors.New("operador reportou implementação incompleta")
	}
	return result, nil
}

// parseClaudeOutput extracts and validates the structured report from the
// `--output-format json` result envelope.
func parseClaudeOutput(b []byte, taskID, executionID string) (report tasks.Report, err error) {
	var envelope struct {
		Type             string          `json:"type"`
		Subtype          string          `json:"subtype"`
		IsError          bool            `json:"is_error"`
		StructuredOutput json.RawMessage `json:"structured_output"`
	}
	if err = json.Unmarshal(bytes.TrimSpace(b), &envelope); err != nil {
		return report, fmt.Errorf("saída JSON do Claude inválida: %w", err)
	}
	if envelope.Type != "result" || envelope.IsError || envelope.Subtype != "success" {
		return report, fmt.Errorf("Claude não concluiu a execução (subtype %q)", envelope.Subtype)
	}
	if len(envelope.StructuredOutput) == 0 || string(envelope.StructuredOutput) == "null" {
		return report, errors.New("Claude não retornou relatório estruturado")
	}
	return ParseReport(envelope.StructuredOutput, taskID, executionID)
}
