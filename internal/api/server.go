package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/logs"
	"github.com/viniciussetti/multi-agent-pipeline/internal/orchestrator"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func Token(path string, create bool) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && create {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return "", err
		}
		var value [32]byte
		if _, err = rand.Read(value[:]); err != nil {
			return "", err
		}
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if errors.Is(e, os.ErrExist) {
			return Token(path, false)
		}
		if e != nil {
			return "", e
		}
		_, err = f.WriteString(hex.EncodeToString(value[:]) + "\n")
		closeErr := f.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("token_file deve ser arquivo regular privado (chmod 600)")
	}
	token := strings.TrimSpace(string(b))
	if len(token) < 32 || len(token) > 1024 {
		return "", errors.New("token inválido")
	}
	return token, nil
}
func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, err error) {
	status, code := http.StatusBadRequest, "invalid_request"
	if errors.Is(err, storage.ErrNotFound) {
		status, code = 404, "not_found"
	}
	if errors.Is(err, storage.ErrConflict) {
		status, code = 409, "conflict"
	}
	write(w, status, map[string]any{"error": ErrorBody{Code: code, Message: logs.Redact(err.Error())}})
}
func Handler(s *orchestrator.Service, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Store.DB.PingContext(r.Context()); err != nil {
			write(w, 503, map[string]string{"status": "unhealthy"})
			return
		}
		write(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) { out, err := s.Status(r.Context()); respond(w, out, err) })
	mux.HandleFunc("GET /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		limit, offset := 50, 0
		var err error
		if v := r.URL.Query().Get("limit"); v != "" {
			limit, err = strconv.Atoi(v)
			if err != nil {
				fail(w, err)
				return
			}
		}
		if v := r.URL.Query().Get("offset"); v != "" {
			offset, err = strconv.Atoi(v)
			if err != nil {
				fail(w, err)
				return
			}
		}
		out, err := s.Store.List(r.Context(), tasks.Status(r.URL.Query().Get("status")), limit, offset)
		respond(w, out, err)
	})
	mux.HandleFunc("POST /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, err)
			return
		}
		out, err := Command(r.Context(), s, "pipeline_create_task", b)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 201, out)
	})
	mux.HandleFunc("GET /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Store.Task(r.Context(), r.PathValue("id"))
		respond(w, out, err)
	})
	mux.HandleFunc("GET /api/tasks/{id}/executions", func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.Store.Task(r.Context(), r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		out, err := s.Store.Executions(r.Context(), r.PathValue("id"))
		respond(w, out, err)
	})
	mux.HandleFunc("GET /api/executions/{id}", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Store.Execution(r.Context(), r.PathValue("id"))
		respond(w, out, err)
	})
	mux.HandleFunc("GET /api/executions/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Logs(r.Context(), r.PathValue("id"))
		respond(w, map[string]string{"logs": out}, err)
	})
	mux.HandleFunc("GET /api/operations/{id}", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Store.Operation(r.Context(), r.PathValue("id"))
		respond(w, out, err)
	})
	mux.HandleFunc("GET /api/workers", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Store.Workers(r.Context(), s.Config.Workers.MaxConcurrent)
		respond(w, out, err)
	})
	mux.HandleFunc("GET /api/memory", func(w http.ResponseWriter, r *http.Request) {
		if !s.Config.Memory.Enabled {
			write(w, 200, map[string]any{"enabled": false})
			return
		}
		_, err := s.Memory.Context(r.Context(), "pipeline connectivity diagnostic")
		out := map[string]any{"enabled": true, "available": err == nil, "workspace": s.Config.Memory.Workspace, "project": s.Config.Memory.Project}
		if err != nil {
			out["warning"] = logs.Redact(err.Error())
		}
		write(w, 200, out)
	})
	mux.HandleFunc("POST /api/tools/{name}", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, err)
			return
		}
		out, err := Command(r.Context(), s, r.PathValue("name"), b)
		respond(w, out, err)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		if ip == nil || !ip.IsLoopback() || r.Header.Get("Origin") != "" {
			write(w, 403, map[string]any{"error": ErrorBody{Code: "forbidden", Message: "somente clientes locais sem Origin"}})
			return
		}
		if r.URL.Path != "/health" {
			provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if token == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
				write(w, 401, map[string]any{"error": ErrorBody{Code: "unauthorized", Message: "Bearer token obrigatório"}})
				return
			}
		}
		if r.Method == "POST" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			write(w, 415, map[string]any{"error": ErrorBody{Code: "content_type", Message: "use application/json"}})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		mux.ServeHTTP(w, r)
	})
}
func respond(w http.ResponseWriter, value any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, value)
}
