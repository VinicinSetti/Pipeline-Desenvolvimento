package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/api"
	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
	"github.com/viniciussetti/multi-agent-pipeline/internal/mcp"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"gopkg.in/yaml.v3"
)

const help = `pipeline — orquestrador local Claude / Codex

  pipeline init                         cria pipeline.yaml e diretórios privados
  pipeline doctor                       verifica ferramentas e configuração
  pipeline start                        executa daemon independente do MCP
  pipeline mcp                          proxy MCP stdio para Claude Code
  pipeline status | tasks | workers      consulta API local
  pipeline tasks --status REVIEW         filtra tarefas
  pipeline task show TASK-ID             detalhes e execuções
  pipeline task create tarefa.json       cria tarefa a partir de JSON
  pipeline dispatch                     libera tarefas elegíveis
  pipeline logs TASK-ID                 últimas 64 KiB da execução mais recente
  pipeline diff TASK-ID                  diff do snapshot submetido
  pipeline review TASK-ID DECISION TEXT  APPROVED / CHANGES_REQUESTED / REJECTED
  pipeline retry TASK-ID TEXT            autoriza nova tentativa com feedback
  pipeline cancel TASK-ID               encerra execução
  pipeline merge TASK-ID                enfileira integração aprovada
  pipeline result EXEC-ID|MERGE-ID       relatório ou estado de integração
  pipeline recover TASK-ID --confirm-process-stopped
  pipeline memory                       diagnóstico da memória compartilhada

Use --config CAMINHO em qualquer posição (padrão: ./pipeline.yaml).
`

func Run(ctx context.Context, args []string, out, errOut io.Writer) error {
	path := "pipeline.yaml"
	rest := []string{}
	for i := 0; i < len(args); i++ {
		if args[i] == "--config" {
			i++
			if i >= len(args) {
				return errors.New("--config exige caminho")
			}
			path = args[i]
		} else if strings.HasPrefix(args[i], "--config=") {
			path = strings.TrimPrefix(args[i], "--config=")
		} else {
			rest = append(rest, args[i])
		}
	}
	args = rest
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, err := io.WriteString(out, help)
		return err
	}
	if args[0] == "init" {
		if len(args) != 1 {
			return errors.New("uso: pipeline init [--config CAMINHO]")
		}
		return Init(path, out)
	}
	if args[0] == "doctor" {
		return Doctor(ctx, path, out)
	}
	c, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("configuração: %w; execute pipeline init", err)
	}
	if args[0] == "start" {
		if len(args) != 1 {
			return errors.New("uso: pipeline start")
		}
		return Start(ctx, c, errOut)
	}
	token, err := api.Token(c.API.TokenFile, false)
	if err != nil {
		return fmt.Errorf("token: %w; execute pipeline init", err)
	}
	client := api.Client{BaseURL: "http://" + net.JoinHostPort(c.API.Host, fmt.Sprint(c.API.Port)), Token: token}
	if args[0] == "mcp" {
		if len(args) != 1 {
			return errors.New("uso: pipeline mcp")
		}
		return mcp.Run(ctx, client)
	}
	var result json.RawMessage
	switch args[0] {
	case "status", "workers", "memory":
		if len(args) != 1 {
			return errors.New("argumentos inesperados")
		}
		result, err = client.Do(ctx, http.MethodGet, "/api/"+args[0], nil)
	case "tasks":
		in := api.ListInput{Limit: 50}
		if len(args) > 1 {
			if len(args) != 3 || args[1] != "--status" {
				return errors.New("uso: pipeline tasks [--status STATUS]")
			}
			in.Status = tasks.Status(args[2])
		}
		result, err = client.Call(ctx, "pipeline_list_tasks", in)
	case "task":
		if len(args) != 3 {
			return errors.New("uso: pipeline task show ID | pipeline task create arquivo.json")
		}
		if args[1] == "show" {
			result, err = client.Call(ctx, "pipeline_get_task", api.IDInput{TaskID: args[2]})
		} else if args[1] == "create" {
			b, e := os.ReadFile(args[2])
			if e != nil {
				return e
			}
			if len(b) > 1<<20 {
				return errors.New("arquivo JSON excede 1 MiB")
			}
			if !json.Valid(b) {
				return errors.New("JSON inválido")
			}
			result, err = client.Do(ctx, "POST", "/api/tasks", json.RawMessage(b))
		} else {
			return errors.New("subcomando task desconhecido")
		}
	case "dispatch":
		if len(args) != 1 {
			return errors.New("uso: pipeline dispatch")
		}
		result, err = client.Call(ctx, "pipeline_dispatch", struct{}{})
	case "diff", "cancel", "merge":
		if len(args) != 2 {
			return fmt.Errorf("uso: pipeline %s TASK-ID", args[0])
		}
		name := map[string]string{"diff": "pipeline_get_diff", "cancel": "pipeline_cancel_task", "merge": "pipeline_merge_task"}[args[0]]
		result, err = client.Call(ctx, name, api.IDInput{TaskID: args[1]})
	case "result":
		if len(args) != 2 {
			return errors.New("uso: pipeline result EXEC-ID|MERGE-ID")
		}
		result, err = client.Call(ctx, "pipeline_get_result", api.ResultInput{ID: args[1]})
	case "review":
		if len(args) != 4 {
			return errors.New("uso: pipeline review TASK-ID DECISION 'justificativa'")
		}
		result, err = client.Call(ctx, "pipeline_review_task", api.ReviewInput{TaskID: args[1], Decision: args[2], Feedback: args[3]})
	case "retry":
		if len(args) != 3 {
			return errors.New("uso: pipeline retry TASK-ID 'feedback'")
		}
		result, err = client.Call(ctx, "pipeline_retry_task", api.RetryInput{TaskID: args[1], Feedback: args[2]})
	case "recover":
		if len(args) != 3 || args[2] != "--confirm-process-stopped" {
			return errors.New("uso: pipeline recover TASK-ID --confirm-process-stopped; verifique os processos antes")
		}
		result, err = client.Call(ctx, "pipeline_recover_task", api.RecoverInput{TaskID: args[1], ConfirmProcessStopped: true})
	case "logs":
		if len(args) != 2 || !tasks.ValidID(args[1]) {
			return errors.New("uso: pipeline logs TASK-ID")
		}
		data, e := client.Do(ctx, "GET", "/api/tasks/"+args[1]+"/executions", nil)
		if e != nil {
			return e
		}
		var executions []tasks.Execution
		if err = json.Unmarshal(data, &executions); err != nil {
			return err
		}
		if len(executions) == 0 {
			return errors.New("tarefa ainda sem execuções")
		}
		result, err = client.Do(ctx, "GET", "/api/executions/"+executions[len(executions)-1].ID+"/logs", nil)
	default:
		return fmt.Errorf("comando desconhecido: %s; use pipeline help", args[0])
	}
	if err != nil {
		return err
	}
	var pretty any
	if err = json.Unmarshal(result, &pretty); err != nil {
		return err
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(pretty)
}
func Init(path string, out io.Writer) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err = os.Stat(path); err == nil {
		return errors.New("configuração já existe; nenhuma alteração aplicada")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	c := config.Default()
	c.Memory.Project = strings.ToLower(filepath.Base(filepath.Dir(path)))
	c.Memory.Project = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '-'
	}, c.Memory.Project)
	if len(c.Memory.Project) > 100 {
		c.Memory.Project = c.Memory.Project[:100]
	}
	if c.Memory.Project == "" || c.Memory.Project[0] < '0' || c.Memory.Project[0] > '9' && c.Memory.Project[0] < 'a' || c.Memory.Project[0] > 'z' {
		c.Memory.Project = "project-" + c.Memory.Project
	}
	if _, err = os.Stat(filepath.Join(filepath.Dir(path), "go.mod")); err == nil {
		c.Validation.Commands = [][]string{{"go", "test", "./..."}}
	}
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	loaded, err := config.Load(path)
	if err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(loaded.Database.Path), loaded.Logging.Directory, loaded.Execution.Worktrees} {
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	if _, err = api.Token(loaded.API.TokenFile, true); err != nil {
		return err
	}
	fmt.Fprintf(out, "Criado %s. Token privado gerado.\nAdicione .pipeline/ e pipeline.yaml ao .gitignore e mantenha o checkout limpo.\nConfigure validation.commands e memória. Para autorizar commits de integração, defina execution.allow_commits: true.\nExecute pipeline doctor e pipeline start em outro terminal.\n", path)
	return nil
}

func boundedContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 10*time.Second)
}
