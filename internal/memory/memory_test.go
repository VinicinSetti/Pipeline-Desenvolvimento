package memory_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/viniciussetti/multi-agent-pipeline/internal/memory"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
	"github.com/viniciussetti/multi-agent-pipeline/internal/testutil"
)

type queryInput struct {
	Workspace string `json:"workspace"`
	Project   string `json:"project"`
	Query     string `json:"query"`
}
type queryOutput struct {
	Hits []string `json:"hits"`
}

func TestOfficialMCPInterfaceAndTemporaryFailure(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "memory-fixture", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "memory_query"}, func(_ context.Context, _ *mcp.CallToolRequest, in queryInput) (*mcp.CallToolResult, queryOutput, error) {
		if in.Workspace != "tests" || in.Project != "isolated" {
			return nil, queryOutput{}, errors.New("wrong scope")
		}
		return nil, queryOutput{Hits: []string{"architectural decision: " + in.Query}}, nil
	})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	c := memory.Client{URL: "http://127.0.0.1:49374/mcp", Workspace: "tests", Project: "isolated", Timeout: time.Second, MaxBytes: 4096, HTTP: testutil.HTTPClient(h)}
	text, err := c.Context(context.Background(), "transactional leases")
	if err != nil || !strings.Contains(text, "transactional leases") {
		t.Fatal(text, err)
	}
	c.HTTP = testutil.HTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "temporarily unavailable", 503) }))
	if _, err = c.Context(context.Background(), "query"); err == nil {
		t.Fatal("unavailability hidden")
	}
	if _, err = c.Call(context.Background(), "memory_missing_tool", nil); err == nil {
		t.Fatal("missing tool accepted")
	}
}
func TestRealAIMemoryCrossClientAndHandoff(t *testing.T) {
	endpoint := os.Getenv("PIPELINE_TEST_AI_MEMORY_URL")
	if endpoint == "" {
		t.Skip("AI Memory real: defina PIPELINE_TEST_AI_MEMORY_URL para habilitar o teste isolado")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	project := strings.ToLower(tasks.ID("integration"))
	first := memory.Client{URL: endpoint, Workspace: "pipeline-tests", Project: project, Timeout: 5 * time.Second, MaxBytes: 16384}
	second := first
	marker := tasks.ID("decision")
	if _, err := first.WriteDecision(ctx, "decisions/lease.md", "# Decision\n"+marker+"\nUse transactional leases."); err != nil {
		t.Fatal(err)
	}
	text, err := second.Context(ctx, marker)
	if err != nil || !strings.Contains(text, marker) {
		t.Fatal(text, err)
	}
	if _, err = first.Call(ctx, "memory_handoff_begin", map[string]any{"summary": "Lease decision saved: " + marker, "next_steps": []string{"Verify transactional reservation"}}); err != nil {
		t.Fatal(err)
	}
	text, err = second.Call(ctx, "memory_handoff_accept", map[string]any{})
	if err != nil || !strings.Contains(text, marker) {
		t.Fatal(text, err)
	}
	t.Logf("Escopo de teste preservado para inspeção: pipeline-tests/%s", project)
}
