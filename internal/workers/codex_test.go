package workers

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

func TestProcessHelper(t *testing.T) {
	if os.Getenv("PIPELINE_TEST_PROCESS") != "1" {
		return
	}
	mode := os.Getenv("PIPELINE_TEST_MODE")
	if mode == "timeout" {
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	if mode == "fail" {
		os.Exit(7)
	}
	var output string
	for i, arg := range os.Args {
		if arg == "--output-last-message" && i+1 < len(os.Args) {
			output = os.Args[i+1]
		}
	}
	if mode == "invalid" {
		_ = os.WriteFile(output, []byte("invalid"), 0600)
		os.Exit(0)
	}
	_ = os.WriteFile(output, []byte(`{"task_id":"TASK-1","execution_id":"EXEC-1","summary":"verified","implementation_status":"COMPLETED","modified_files":[],"tests_executed":[],"issues":[],"recommendations":[]}`), 0600)
	os.Exit(0)
}
func fixture(t *testing.T, mode string) (CodexWorker, Request) {
	t.Helper()
	t.Setenv("PIPELINE_TEST_PROCESS", "1")
	t.Setenv("PIPELINE_TEST_MODE", mode)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-codex")
	quoted := "'" + strings.ReplaceAll(bin, "'", "'\"'\"'") + "'"
	if err = os.WriteFile(script, []byte("#!/bin/sh\nexec "+quoted+" -test.run=TestProcessHelper -- \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return CodexWorker{Executable: script, Sandbox: "workspace-write"}, Request{Task: tasks.Task{ID: "TASK-1"}, Execution: tasks.Execution{ID: "EXEC-1", WorktreePath: dir}, Directory: dir, Log: io.Discard}
}
func TestCodexExecutionOutcomes(t *testing.T) {
	for _, mode := range []string{"success", "fail", "invalid", "timeout", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			w, r := fixture(t, mode)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if mode == "timeout" {
				ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancel()
			}
			if mode == "cancel" {
				t.Setenv("PIPELINE_TEST_MODE", "timeout")
				r.Started = func(int) error { cancel(); return nil }
			}
			result, err := w.Execute(ctx, r)
			if mode == "success" {
				if err != nil || result.Report == nil {
					t.Fatal(result, err)
				}
			} else if err == nil {
				t.Fatalf("mode %s should fail", mode)
			}
			if mode == "fail" && result.ExitCode != 7 {
				t.Fatal(result.ExitCode)
			}
		})
	}
}
func TestReportRejectsMissingFieldsAndWrongIdentity(t *testing.T) {
	for _, b := range []string{`{}`, `{"task_id":"wrong"}`, `[]`, `null`, `{} {}`} {
		if _, err := ParseReport([]byte(b), "TASK-1", "EXEC-1"); err == nil {
			t.Fatal("invalid accepted", b)
		}
	}
}
