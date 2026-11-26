package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/viniciussetti/multi-agent-pipeline/internal/api"
	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
	gitrepo "github.com/viniciussetti/multi-agent-pipeline/internal/git"
	pipelineMCP "github.com/viniciussetti/multi-agent-pipeline/internal/mcp"
	"github.com/viniciussetti/multi-agent-pipeline/internal/orchestrator"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/testutil"
	"gopkg.in/yaml.v3"
	"io"
	"log/slog"
)

func TestMCPStdioHelper(t *testing.T) {
	if os.Getenv("PIPELINE_MCP_TEST") != "1" {
		return
	}
	ctx := context.Background()
	c, err := config.Load(os.Getenv("PIPELINE_MCP_CONFIG"))
	if err != nil {
		os.Exit(2)
	}
	repo, err := gitrepo.Open(ctx, c.Project.Repository, c.Execution.Worktrees, c.Project.Branch)
	if err != nil {
		os.Exit(3)
	}
	store, err := storage.Open(ctx, c.Database.Path, repo.Path, repo.Target, c.Pipeline.Name)
	if err != nil {
		os.Exit(4)
	}
	service := orchestrator.New(c, store, repo, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	token, err := api.Token(c.API.TokenFile, false)
	if err != nil {
		os.Exit(5)
	}
	client := api.Client{BaseURL: "http://127.0.0.1:8765", Token: token, HTTP: testutil.HTTPClient(api.Handler(service, token))}
	err = pipelineMCP.Run(ctx, client)
	store.Close()
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
func TestStdioInitializeListToolsCreateStatusAndErrors(t *testing.T) {
	s := testutil.Service(t, nil)
	s.Config.API.TokenFile = filepath.Join(s.Git.Path, ".pipeline", "api.token")
	token, err := api.Token(s.Config.API.TokenFile, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := yaml.Marshal(s.Config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Git.Path, "pipeline.yaml")
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=TestMCPStdioHelper")
	command.Env = append(os.Environ(), "PIPELINE_MCP_TEST=1", "PIPELINE_MCP_CONFIG="+path)
	client := sdk.NewClient(&sdk.Implementation{Name: "protocol-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &sdk.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 12 {
		t.Fatal(tools, err)
	}
	for _, tc := range []struct {
		name    string
		args    map[string]any
		success bool
	}{
		{"pipeline_get_status", map[string]any{}, true},
		{"pipeline_create_task", map[string]any{"title": "via MCP", "description": "real stdio transport", "acceptance_criteria": []string{"persisted"}}, true},
		{"pipeline_create_task", map[string]any{"title": "incomplete"}, false},
		{"pipeline_dispatch", map[string]any{"shell": "touch /tmp/unwanted"}, false},
		{"pipeline_get_task", map[string]any{"task_id": "TASK-missing"}, false},
	} {
		result, e := session.CallTool(ctx, &sdk.CallToolParams{Name: tc.name, Arguments: tc.args})
		success := e == nil && !result.IsError
		if success != tc.success {
			t.Fatalf("%s: result=%v err=%v", tc.name, result, e)
		}
		if success {
			for _, content := range result.Content {
				if text, ok := content.(*sdk.TextContent); ok && !json.Valid([]byte(text.Text)) {
					t.Fatal("tool returned invalid JSON")
				}
			}
		}
	}
	// Closing stdio leaves the independently hosted daemon/API available.
	if err = session.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = (api.Client{BaseURL: "http://127.0.0.1:8765", Token: token, HTTP: testutil.HTTPClient(api.Handler(s, token))}).Call(ctx, "pipeline_get_status", struct{}{}); err != nil {
		t.Fatal(err)
	}
}
