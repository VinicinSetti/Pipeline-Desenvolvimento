package logs

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundedCaptureAndRedactionAcrossWrites(t *testing.T) {
	t.Setenv("PIPELINE_TEST_API_KEY", "secret-credential-value")
	var out bytes.Buffer
	w := NewWriter(&out, 200)
	_, _ = w.Write([]byte("Authorization: Bear"))
	_, _ = w.Write([]byte("er secret-credential-value\n"))
	_, _ = w.Write(bytes.Repeat([]byte("x\n"), 300))
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if out.Len() > 200 || strings.Contains(out.String(), "secret-credential") {
		t.Fatal(out.String())
	}
}
func TestTailReadsBoundedBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	value, err := Tail(path, 2048)
	if err != nil || len(value) != 2048 {
		t.Fatal(len(value), err)
	}
}
