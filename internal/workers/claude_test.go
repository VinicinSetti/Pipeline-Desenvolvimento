package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

const claudeReport = `{"task_id":"TASK-1","execution_id":"EXEC-1","summary":"verified","implementation_status":"%s","modified_files":[],"tests_executed":[],"issues":[],"recommendations":[]}`

// TestClaudeProcessHelper impersonates the claude CLI for the tests below.
func TestClaudeProcessHelper(t *testing.T) {
	if os.Getenv("PIPELINE_TEST_CLAUDE") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	if out := os.Getenv("PIPELINE_TEST_ARGS"); out != "" {
		b, _ := json.Marshal(args)
		_ = os.WriteFile(out, b, 0600)
	}
	prompt, _ := io.ReadAll(os.Stdin)
	if !strings.Contains(string(prompt), "modo OPERADOR") || !strings.Contains(string(prompt), "TASK-1") {
		os.Exit(3)
	}
	switch os.Getenv("PIPELINE_TEST_MODE") {
	case "timeout":
		time.Sleep(30 * time.Second)
	case "fail":
		os.Exit(7)
	case "invalid":
		fmt.Print("not json")
	case "error":
		fmt.Print(`{"type":"result","subtype":"error_max_turns","is_error":true}`)
	case "missing":
		fmt.Print(`{"type":"result","subtype":"success","is_error":false,"result":"done"}`)
	case "partial":
		fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"structured_output":%s}`, fmt.Sprintf(claudeReport, "PARTIAL"))
	default:
		fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"structured_output":%s}`, fmt.Sprintf(claudeReport, "COMPLETED"))
	}
	os.Exit(0)
}

func claudeFixture(t *testing.T, mode, sandbox string) (ClaudeWorker, Request, string) {
	t.Helper()
	t.Setenv("PIPELINE_TEST_CLAUDE", "1")
	t.Setenv("PIPELINE_TEST_MODE", mode)
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.json")
	t.Setenv("PIPELINE_TEST_ARGS", argsFile)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "fake-claude")
	quoted := "'" + strings.ReplaceAll(bin, "'", "'\"'\"'") + "'"
	if err = os.WriteFile(script, []byte("#!/bin/sh\nexec "+quoted+" -test.run=TestClaudeProcessHelper -- \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	w := ClaudeWorker{Executable: script, Model: "claude-sonnet-5-5", Effort: "medium", Sandbox: sandbox}
	r := Request{Task: tasks.Task{ID: "TASK-1"}, Execution: tasks.Execution{ID: "EXEC-1", WorktreePath: dir}, Directory: dir, Log: io.Discard}
	return w, r, argsFile
}

func TestClaudeExecutionOutcomes(t *testing.T) {
	for _, mode := range []string{"success", "fail", "invalid", "error", "missing", "partial", "timeout", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			w, r, _ := claudeFixture(t, mode, "workspace-write")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if mode == "timeout" {
				ctx, cancel = context.WithTimeout(ctx, 200*time.Millisecond)
				defer cancel()
			}
			if mode == "cancel" {
				t.Setenv("PIPELINE_TEST_MODE", "timeout")
				r.Started = func(int) error { cancel(); return nil }
			}
			result, err := w.Execute(ctx, r)
			switch mode {
			case "success":
				if err != nil || result.Report == nil || result.Report.ImplementationStatus != "COMPLETED" {
					t.Fatal(result, err)
				}
				if _, e := os.Stat(filepath.Join(r.Directory, "report.json")); e != nil {
					t.Fatal("report.json not persisted", e)
				}
			case "partial":
				if err == nil || result.Report == nil {
					t.Fatal("partial report must be kept and fail", err)
				}
			default:
				if err == nil {
					t.Fatalf("mode %s should fail", mode)
				}
			}
			if mode == "fail" && result.ExitCode != 7 {
				t.Fatal(result.ExitCode)
			}
		})
	}
}

func TestClaudeArgumentsEnforceIsolation(t *testing.T) {
	for _, sandbox := range []string{"workspace-write", "read-only"} {
		t.Run(sandbox, func(t *testing.T) {
			w, r, argsFile := claudeFixture(t, "success", sandbox)
			if _, err := w.Execute(context.Background(), r); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatal(err)
			}
			var args []string
			if err = json.Unmarshal(b, &args); err != nil {
				t.Fatal(err)
			}
			value := func(flag string) string {
				i := slices.Index(args, flag)
				if i < 0 || i+1 >= len(args) {
					t.Fatalf("missing %s in %v", flag, args)
				}
				return args[i+1]
			}
			if value("--model") != "claude-sonnet-5-5" || value("--effort") != "medium" || value("--output-format") != "json" || value("--setting-sources") != "" {
				t.Fatal(args)
			}
			for _, flag := range []string{"-p", "--no-session-persistence", "--strict-mcp-config"} {
				if !slices.Contains(args, flag) {
					t.Fatalf("missing %s", flag)
				}
			}
			var schema map[string]any
			if err = json.Unmarshal([]byte(value("--json-schema")), &schema); err != nil || schema["type"] != "object" {
				t.Fatal("schema not passed", err)
			}
			var settings struct {
				Sandbox struct {
					Enabled                  bool `json:"enabled"`
					AllowUnsandboxedCommands bool `json:"allowUnsandboxedCommands"`
				} `json:"sandbox"`
				Permissions struct {
					Deny []string `json:"deny"`
				} `json:"permissions"`
				Env map[string]string `json:"env"`
			}
			if err = json.Unmarshal([]byte(value("--settings")), &settings); err != nil {
				t.Fatal(err)
			}
			if !settings.Sandbox.Enabled || settings.Sandbox.AllowUnsandboxedCommands || !slices.Contains(settings.Permissions.Deny, "WebFetch") || !slices.Contains(settings.Permissions.Deny, "WebSearch") {
				t.Fatal("isolation settings missing", settings)
			}
			if settings.Env["GOCACHE"] == "" || settings.Env["GOPROXY"] != "off" {
				t.Fatal("Go cache environment missing", settings.Env)
			}
			readOnly := slices.Contains(settings.Permissions.Deny, "Write") && value("--permission-mode") == "default"
			if (sandbox == "read-only") != readOnly {
				t.Fatal("read-only mode mismatch", args)
			}
		})
	}
}

func TestClaudeRejectsInvalidConfiguration(t *testing.T) {
	r := Request{Task: tasks.Task{ID: "TASK-1"}, Execution: tasks.Execution{ID: "EXEC-1", WorktreePath: t.TempDir()}, Directory: t.TempDir(), Log: io.Discard}
	for _, w := range []ClaudeWorker{{Executable: "claude", Model: "m", Sandbox: "danger"}, {Executable: "claude", Sandbox: "workspace-write"}} {
		if _, err := w.Execute(context.Background(), r); err == nil {
			t.Fatal("invalid configuration accepted", w)
		}
	}
}
