package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStrictConfig(t *testing.T) {
	for _, text := range []string{"unknown: true", "workers:\n  max_concurrent: 0", "api:\n  host: 0.0.0.0", "execution:\n  auto_merge: true", "workers:\n  sandbox: danger-full-access", "pipeline:\n  name: a\n---\npipeline:\n  name: b"} {
		p := filepath.Join(t.TempDir(), "pipeline.yaml")
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Fatalf("aceitou %q", text)
		}
	}
	p := filepath.Join(t.TempDir(), "pipeline.yaml")
	if err := os.WriteFile(p, []byte("project:\n  repository: .\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(c.Project.Repository) || c.Workers.MaxConcurrent != 3 {
		t.Fatal(c)
	}
}

func TestWorkerProviders(t *testing.T) {
	load := func(text string) (Config, error) {
		p := filepath.Join(t.TempDir(), "pipeline.yaml")
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return Load(p)
	}
	c, err := load("workers:\n  provider: claude-code\n  executable: claude\n  model: claude-sonnet-5-5\n  effort: medium\n")
	if err != nil || c.Workers.Provider != "claude-code" || c.Workers.Model != "claude-sonnet-5-5" || c.Workers.Effort != "medium" {
		t.Fatal(c.Workers, err)
	}
	for _, text := range []string{
		"workers:\n  provider: claude-code\n  executable: claude\n",
		"workers:\n  provider: claude-code\n  executable: claude\n  model: m\n  effort: extreme\n",
		"workers:\n  provider: codex\n  model: m\n",
		"workers:\n  provider: gemini\n",
	} {
		if _, err := load(text); err == nil {
			t.Fatalf("aceitou %q", text)
		}
	}
}
