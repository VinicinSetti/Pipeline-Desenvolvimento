package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/api"
	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
	gitrepo "github.com/viniciussetti/multi-agent-pipeline/internal/git"
	"github.com/viniciussetti/multi-agent-pipeline/internal/memory"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
)

func Doctor(ctx context.Context, path string, out io.Writer) error {
	failures := 0
	check := func(name string, err error, hint string) {
		if err != nil {
			failures++
			fmt.Fprintf(out, "[FALHA] %s: %s. %s\n", name, err, hint)
		} else {
			fmt.Fprintf(out, "[OK] %s\n", name)
		}
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		check("macOS ARM64", nil, "")
	} else {
		fmt.Fprintf(out, "[AVISO] plataforma %s/%s; alvo suportado: macOS ARM64\n", runtime.GOOS, runtime.GOARCH)
	}
	for _, tool := range []struct{ name, hint string }{{"go", "Instale Go: https://go.dev/dl/"}, {"git", "Instale Git/Xcode Command Line Tools."}, {"claude", "Instale Claude Code: https://code.claude.com/docs/en/setup"}, {"codex", "Instale Codex: https://developers.openai.com/codex/cli/"}, {"ai-memory", "Instale AI Memory: https://github.com/akitaonrails/ai-memory/releases"}} {
		_, err := exec.LookPath(tool.name)
		check(tool.name, err, tool.hint)
	}
	c, err := config.Load(path)
	check("configuração YAML", err, "Execute pipeline init.")
	if err != nil {
		return fmt.Errorf("doctor: %d verificação(ões) falharam", failures)
	}
	for _, executable := range []string{c.Workers.Executable, c.Memory.Executable} {
		_, err := exec.LookPath(executable)
		check("executável "+executable, err, "Corrija o caminho na configuração.")
	}
	probe, done := boundedContext(ctx)
	top, err := gitrepo.Run(probe, c.Project.Repository, "rev-parse", "--show-toplevel")
	done()
	check("repositório Git", err, "Use um repositório com commit inicial.")
	if err == nil {
		probe, done = boundedContext(ctx)
		_, err = gitrepo.Run(probe, top, "rev-parse", "--verify", "HEAD")
		done()
		check("commit-base", err, "Crie o commit inicial manualmente.")
		probe, done = boundedContext(ctx)
		dirty, e := gitrepo.Run(probe, top, "status", "--porcelain")
		done()
		if e != nil {
			check("checkout", e, "")
		} else if dirty != "" {
			fmt.Fprintln(out, "[AVISO] checkout possui alterações; dispatch exige base limpa.")
		}
	}
	for _, dir := range []string{filepath.Dir(c.Database.Path), c.Execution.Worktrees, c.Logging.Directory} {
		info, e := os.Stat(dir)
		if e == nil && !info.IsDir() {
			e = fmt.Errorf("não é diretório")
		}
		if e == nil {
			var file *os.File
			file, e = os.CreateTemp(dir, ".doctor-*")
			if e == nil {
				name := file.Name()
				file.Close()
				e = os.Remove(name)
			}
		}
		check("diretório e escrita "+dir, e, "Execute pipeline init e revise as permissões.")
	}
	if _, e := os.Stat(c.Database.Path); e == nil {
		probe, done = boundedContext(ctx)
		canonical, e := filepath.EvalSymlinks(c.Project.Repository)
		if e == nil {
			e = storage.Check(probe, c.Database.Path, canonical)
		}
		done()
		check("SQLite", e, "Revise database.path e permissões.")
	} else {
		fmt.Fprintln(out, "[AVISO] SQLite será criado no primeiro pipeline start.")
	}
	_, err = api.Token(c.API.TokenFile, false)
	check("token privado da API", err, "Execute pipeline init ou restaure token_file com modo 600.")
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeDir == "" {
		home, e := os.UserHomeDir()
		if e == nil {
			claudeDir = filepath.Join(home, ".claude")
		}
	}
	found := false
	home, _ := os.UserHomeDir()
	for _, file := range []string{filepath.Join(c.Project.Repository, ".mcp.json"), filepath.Join(home, ".claude.json"), filepath.Join(claudeDir, ".claude.json")} {
		if b, e := os.ReadFile(file); e == nil && strings.Contains(string(b), "pipeline") {
			found = true
		}
	}
	if found {
		check("registro MCP pipeline detectado (verifique com claude mcp list)", nil, "")
	} else {
		check("registro MCP pipeline", fmt.Errorf("não detectado"), "Siga docs/installation.md; o doctor não altera configurações do Claude.")
	}
	if c.Validation.RequireTests && len(c.Validation.Commands) == 0 {
		check("testes obrigatórios", fmt.Errorf("validation.commands vazio"), "Defina comandos argv de teste do projeto.")
	}
	if c.Memory.Enabled {
		client := memory.Client{URL: c.Memory.URL, Workspace: c.Memory.Workspace, Project: c.Memory.Project, Timeout: time.Duration(c.Memory.TimeoutSeconds) * time.Second, MaxBytes: c.Memory.MaxContextBytes}
		_, err = client.Context(ctx, "pipeline doctor diagnostic")
		if err != nil && !c.Memory.Required {
			fmt.Fprintf(out, "[AVISO] AI Memory indisponível: %v. Execute scripts/setup-memory.sh --check.\n", err)
		} else {
			check("AI Memory MCP", err, "Revise URL, escopo e AI_MEMORY_AUTH_TOKEN.")
		}
	}
	if failures > 0 {
		return fmt.Errorf("doctor: %d verificação(ões) falharam", failures)
	}
	return nil
}
