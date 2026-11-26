package logs

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

var secretPattern = regexp.MustCompile(`(?i)(bearer\s+|(?:api[_-]?key|token|password|secret)["'\s]*[:=]["'\s]*)([^\s,"'}]+)`)

func Redact(s string) string {
	s = secretPattern.ReplaceAllString(s, "${1}[REDACTED]")
	for _, v := range os.Environ() {
		key, value, ok := strings.Cut(v, "=")
		key = strings.ToUpper(key)
		if ok && len(value) >= 8 && (strings.Contains(key, "TOKEN") || strings.Contains(key, "SECRET") || strings.Contains(key, "PASSWORD") || strings.Contains(key, "API_KEY")) {
			s = strings.ReplaceAll(s, value, "[REDACTED]")
		}
	}
	return s
}

type Writer struct {
	mu      sync.Mutex
	pending []byte
	out     *process.LimitedWriter
}

func NewWriter(w io.Writer, max int64) *Writer {
	return &Writer{out: &process.LimitedWriter{W: w, Left: max}}
}
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	for len(p) > 0 {
		room := 65536 - len(w.pending)
		count := len(p)
		if count > room {
			count = room
		}
		w.pending = append(w.pending, p[:count]...)
		p = p[count:]
		for {
			index := bytes.IndexByte(w.pending, '\n')
			if index < 0 {
				break
			}
			if _, err := io.WriteString(w.out, Redact(string(w.pending[:index+1]))); err != nil {
				return 0, err
			}
			w.pending = w.pending[index+1:]
		}
		if len(w.pending) >= 65536 {
			if _, err := io.WriteString(w.out, "[overlong log record omitted]\n"); err != nil {
				return 0, err
			}
			w.pending = nil
		}
	}
	return n, nil
}
func (w *Writer) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := io.WriteString(w.out, Redact(string(w.pending)))
	w.pending = nil
	return err
}
func Tail(path string, max int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return "", err
	}
	offset := stat.Size() - max
	if offset < 0 {
		offset = 0
	}
	if _, err = f.Seek(offset, io.SeekStart); err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(f, max))
	return Redact(string(b)), err
}

// Retain only removes expired worker logs. Reports and operational evidence stay in SQLite.
func Retain(root string, days int, active map[string]bool) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	for _, entry := range entries {
		if !entry.IsDir() || active[entry.Name()] || !tasks.ValidID(entry.Name()) || !strings.HasPrefix(entry.Name(), "EXEC-") {
			continue
		}
		p := filepath.Join(root, entry.Name(), "worker.log")
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
			if err = os.Remove(p); err != nil {
				return err
			}
		}
	}
	return nil
}
