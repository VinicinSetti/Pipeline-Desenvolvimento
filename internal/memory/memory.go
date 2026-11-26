// Package memory uses the official ai-memory MCP interface; it owns no memory database.
package memory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Client struct {
	URL, Workspace, Project string
	Timeout                 time.Duration
	MaxBytes                int
	HTTP                    *http.Client
}
type authTransport struct {
	token string
	base  http.RoundTripper
}

func (t authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if t.token != "" {
		r.Header.Set("Authorization", "Bearer "+t.token)
	}
	resp, err := t.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if resp.ContentLength > 4<<20 {
		resp.Body.Close()
		return nil, errors.New("resposta de memória excede limite")
	}
	resp.Body = &limitedBody{Reader: io.LimitReader(resp.Body, (4<<20)+1), Closer: resp.Body}
	return resp, nil
}

type limitedBody struct {
	io.Reader
	io.Closer
}

func (c Client) Call(ctx context.Context, name string, args map[string]any) (string, error) {
	if c.Workspace == "" || c.Project == "" {
		return "", errors.New("memory.workspace e memory.project obrigatórios")
	}
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("memory.url inválida")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")) {
		return "", errors.New("memory.url exige HTTPS ou loopback HTTP")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	httpClient := &http.Client{Timeout: c.Timeout, Transport: authTransport{token: os.Getenv("AI_MEMORY_AUTH_TOKEN"), base: http.DefaultTransport}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	if c.HTTP != nil {
		httpClient = c.HTTP
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "pipeline-memory", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: c.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		return "", fmt.Errorf("AI Memory indisponível: %w", err)
	}
	defer session.Close()
	if args == nil {
		args = map[string]any{}
	}
	args["workspace"], args["project"] = c.Workspace, c.Project
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	if result.IsError {
		return "", errors.New("AI Memory retornou erro da ferramenta " + name)
	}
	var b strings.Builder
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			remaining := c.MaxBytes - b.Len()
			if remaining <= 0 {
				break
			}
			value := text.Text
			if len(value) > remaining {
				value = value[:remaining]
			}
			b.WriteString(value)
		}
	}
	return b.String(), nil
}
func (c Client) Context(ctx context.Context, query string) (string, error) {
	return c.Call(ctx, "memory_query", map[string]any{"query": query})
}
func (c Client) WriteDecision(ctx context.Context, path, body string) (string, error) {
	return c.Call(ctx, "memory_write_page", map[string]any{"path": path, "body": body, "create_only": true})
}
