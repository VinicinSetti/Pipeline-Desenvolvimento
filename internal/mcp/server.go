// Package mcp exposes a stdio proxy. The daemon survives client disconnection.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/viniciussetti/multi-agent-pipeline/internal/api"
)

type Definition struct {
	Name, Description string
	Properties        map[string]any
	Required          []string
}

func str(description string) map[string]any {
	return map[string]any{"type": "string", "minLength": 1, "description": description}
}
func Definitions() []Definition {
	id := func() map[string]any { return map[string]any{"task_id": str("ID da tarefa")} }
	return []Definition{
		{"pipeline_create_task", "Cria tarefa pendente; critérios verificáveis obrigatórios", map[string]any{"title": str("Título"), "description": str("Escopo e restrições"), "priority": map[string]any{"type": "integer", "minimum": -1000, "maximum": 1000}, "dependencies": map[string]any{"type": "array", "items": str("ID existente")}, "acceptance_criteria": map[string]any{"type": "array", "minItems": 1, "items": str("Critério verificável")}, "timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 86400}}, []string{"title", "description", "acceptance_criteria"}},
		{"pipeline_list_tasks", "Lista tarefas por estado e página", map[string]any{"status": map[string]any{"type": "string", "enum": []string{"PENDING", "BLOCKED", "QUEUED", "RUNNING", "REVIEW", "DONE", "FAILED", "CANCELLED"}}, "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 200}, "offset": map[string]any{"type": "integer", "minimum": 0}}, nil},
		{"pipeline_get_task", "Detalhes e histórico de execuções", id(), []string{"task_id"}},
		{"pipeline_dispatch", "Libera tarefas pendentes; dependências aguardam integração", map[string]any{}, nil},
		{"pipeline_get_status", "Estados, leases, capacidade e falhas recentes", map[string]any{}, nil},
		{"pipeline_get_result", "Consulta execução EXEC-* ou operação de integração MERGE-*", map[string]any{"id": str("execution_id ou operation_id")}, []string{"id"}},
		{"pipeline_get_diff", "Diff imutável do conteúdo submetido à revisão (limitado a 4 MiB)", id(), []string{"task_id"}},
		{"pipeline_review_task", "Registra revisão justificada do último resultado", map[string]any{"task_id": str("ID da tarefa"), "decision": map[string]any{"type": "string", "enum": []string{"APPROVED", "CHANGES_REQUESTED", "REJECTED"}}, "feedback": str("Justificativa e correções")}, []string{"task_id", "decision", "feedback"}},
		{"pipeline_retry_task", "Nova tentativa explícita, preservando contexto e respeitando orçamento", map[string]any{"task_id": str("ID da tarefa"), "feedback": str("Correções; usa revisão anterior quando omitido")}, []string{"task_id"}},
		{"pipeline_cancel_task", "Solicita cancelamento e encerramento do grupo de processos", id(), []string{"task_id"}},
		{"pipeline_merge_task", "Enfileira integração aprovada; retorna MERGE-* para acompanhamento", id(), []string{"task_id"}},
		{"pipeline_recover_task", "Libera worker/gate órfão SOMENTE após confirmar que todos os processos pararam", map[string]any{"task_id": str("ID da tarefa"), "confirm_process_stopped": map[string]any{"type": "boolean"}}, []string{"task_id", "confirm_process_stopped"}},
	}
}
func New(client api.Client) *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "pipeline", Version: "0.1.0"}, nil)
	for _, definition := range Definitions() {
		name := definition.Name
		required := definition.Required
		if required == nil {
			required = []string{}
		}
		schemaMap := map[string]any{"type": "object", "properties": definition.Properties, "required": required, "additionalProperties": false}
		schemaBytes, _ := json.Marshal(schemaMap)
		var schema jsonschema.Schema
		if err := json.Unmarshal(schemaBytes, &schema); err != nil {
			panic(err)
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			panic(err)
		}
		s.AddTool(&sdk.Tool{Name: name, Description: definition.Description, InputSchema: schemaMap}, func(ctx context.Context, r *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			var args map[string]any
			if len(r.Params.Arguments) > 0 {
				if err := json.Unmarshal(r.Params.Arguments, &args); err != nil {
					return nil, err
				}
			}
			if args == nil {
				args = map[string]any{}
			}
			if err := resolved.Validate(args); err != nil {
				return nil, fmt.Errorf("argumentos inválidos: %w", err)
			}
			result, err := client.Call(ctx, name, args)
			if err != nil {
				b, _ := json.Marshal(map[string]any{"error": map[string]string{"code": "orchestrator_error", "message": err.Error()}})
				return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: string(b)}}}, nil
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(result)}}}, nil
		})
	}
	return s
}
func Run(ctx context.Context, client api.Client) error {
	return New(client).Run(ctx, &sdk.StdioTransport{})
}
