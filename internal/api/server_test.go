package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/viniciussetti/multi-agent-pipeline/internal/api"
	"github.com/viniciussetti/multi-agent-pipeline/internal/testutil"
)

func TestAuthorizationValidationAndCRUD(t *testing.T) {
	s := testutil.Service(t, nil)
	h := api.Handler(s, "test-private-token")
	for _, tc := range []struct {
		path, token, host, origin, body string
		code                            int
	}{
		{"/health", "", "127.0.0.1", "", "", 200},
		{"/api/status", "", "127.0.0.1", "", "", 401},
		{"/api/status", "test-private-token", "evil.example", "", "", 403},
		{"/api/status", "test-private-token", "127.0.0.1", "https://evil.example", "", 403},
		{"/api/status", "test-private-token", "127.0.0.1", "", "", 200},
		{"/api/tasks", "test-private-token", "127.0.0.1", "", `{"title":"bad"}`, 400},
		{"/api/tasks", "test-private-token", "127.0.0.1", "", `{"title":"ok","description":"work","acceptance_criteria":["tested"],"command":"rm -rf /"}`, 400},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.body != "" {
			r = httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
		}
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	c := api.Client{BaseURL: "http://127.0.0.1:8765", Token: "test-private-token", HTTP: testutil.HTTPClient(h)}
	ctx := context.Background()
	b, err := c.Call(ctx, "pipeline_create_task", map[string]any{"title": "feature", "description": "implement feature", "acceptance_criteria": []string{"tested"}})
	if err != nil {
		t.Fatal(err)
	}
	var task map[string]any
	if err = json.Unmarshal(b, &task); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Do(ctx, http.MethodGet, "/api/tasks/"+task["id"].(string), nil); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Call(ctx, "pipeline_list_tasks", map[string]any{"limit": -1}); err == nil {
		t.Fatal("invalid pagination accepted")
	}
	if _, err = c.Call(ctx, "pipeline_create_task", map[string]any{"title": "bad"}); err == nil {
		t.Fatal("bad task accepted")
	}
}
