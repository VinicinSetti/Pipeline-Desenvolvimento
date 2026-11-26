package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Pipeline struct {
		Name string `yaml:"name"`
		Mode string `yaml:"mode"`
	} `yaml:"pipeline"`
	Project struct {
		Repository string `yaml:"repository"`
		Branch     string `yaml:"branch"`
	} `yaml:"project"`
	Orchestrator struct {
		Provider       string `yaml:"provider"`
		ReviewRequired bool   `yaml:"review_required"`
	} `yaml:"orchestrator"`
	Workers struct {
		Provider       string `yaml:"provider"`
		Executable     string `yaml:"executable"`
		MaxConcurrent  int    `yaml:"max_concurrent"`
		TimeoutMinutes int    `yaml:"timeout_minutes"`
		MaxRetries     int    `yaml:"max_retries"`
		Sandbox        string `yaml:"sandbox"`
		// Model and Effort apply to the claude-code provider only.
		Model  string `yaml:"model"`
		Effort string `yaml:"effort"`
	} `yaml:"workers"`
	Scheduler struct {
		Enabled          bool `yaml:"enabled"`
		PollSeconds      int  `yaml:"poll_interval_seconds"`
		LeaseSeconds     int  `yaml:"lease_duration_seconds"`
		HeartbeatSeconds int  `yaml:"heartbeat_interval_seconds"`
	} `yaml:"scheduler"`
	Execution struct {
		Isolation        string `yaml:"isolation"`
		AutoMerge        bool   `yaml:"auto_merge"`
		RequireCleanBase bool   `yaml:"require_clean_base"`
		PreserveFailed   bool   `yaml:"preserve_failed_worktrees"`
		Worktrees        string `yaml:"worktrees"`
		AllowCommits     bool   `yaml:"allow_commits"`
	} `yaml:"execution"`
	Memory struct {
		Provider        string `yaml:"provider"`
		Enabled         bool   `yaml:"enabled"`
		Required        bool   `yaml:"required"`
		Executable      string `yaml:"executable"`
		URL             string `yaml:"url"`
		Workspace       string `yaml:"workspace"`
		Project         string `yaml:"project"`
		TimeoutSeconds  int    `yaml:"timeout_seconds"`
		MaxContextBytes int    `yaml:"max_context_bytes"`
	} `yaml:"memory"`
	Database struct {
		Driver string `yaml:"driver"`
		Path   string `yaml:"path"`
	} `yaml:"database"`
	API struct {
		Host      string `yaml:"host"`
		Port      int    `yaml:"port"`
		TokenFile string `yaml:"token_file"`
	} `yaml:"api"`
	Logging struct {
		Level         string `yaml:"level"`
		Format        string `yaml:"format"`
		Directory     string `yaml:"directory"`
		MaxBytes      int64  `yaml:"max_bytes"`
		RetentionDays int    `yaml:"retention_days"`
	} `yaml:"logging"`
	Validation struct {
		RequireTests   bool       `yaml:"require_tests"`
		RequireReview  bool       `yaml:"require_review"`
		Commands       [][]string `yaml:"commands"`
		TimeoutSeconds int        `yaml:"timeout_seconds"`
	} `yaml:"validation"`
}

func Default() Config {
	var c Config
	c.Pipeline.Name, c.Pipeline.Mode = "multi-agent-pipeline", "hybrid"
	c.Project.Repository = "."
	c.Orchestrator.Provider, c.Orchestrator.ReviewRequired = "claude-code", true
	c.Workers.Provider, c.Workers.Executable, c.Workers.Sandbox = "codex", "codex", "workspace-write"
	c.Workers.MaxConcurrent, c.Workers.TimeoutMinutes, c.Workers.MaxRetries = 3, 30, 2
	c.Scheduler.Enabled = true
	c.Scheduler.PollSeconds, c.Scheduler.LeaseSeconds, c.Scheduler.HeartbeatSeconds = 2, 60, 10
	c.Execution.Isolation, c.Execution.Worktrees = "git-worktree", ".pipeline/worktrees"
	c.Execution.RequireCleanBase, c.Execution.PreserveFailed = true, true
	c.Memory.Provider, c.Memory.Enabled, c.Memory.Executable = "ai-memory", true, "ai-memory"
	c.Memory.URL, c.Memory.Workspace, c.Memory.Project = "http://127.0.0.1:49374/mcp", "default", "multi-agent-pipeline"
	c.Memory.TimeoutSeconds, c.Memory.MaxContextBytes = 10, 16384
	c.Database.Driver, c.Database.Path = "sqlite", ".pipeline/pipeline.db"
	c.API.Host, c.API.Port, c.API.TokenFile = "127.0.0.1", 8765, ".pipeline/api.token"
	c.Logging.Level, c.Logging.Format, c.Logging.Directory = "info", "json", ".pipeline/logs"
	c.Logging.MaxBytes, c.Logging.RetentionDays = 8<<20, 30
	c.Validation.RequireTests, c.Validation.RequireReview, c.Validation.TimeoutSeconds = true, true, 300
	return c
}

func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return c, errors.New("a configuração deve conter um único documento YAML")
	}
	if err := c.Validate(); err != nil {
		return c, err
	}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return c, err
	}
	for _, p := range []*string{&c.Project.Repository, &c.Execution.Worktrees, &c.Database.Path, &c.API.TokenFile, &c.Logging.Directory} {
		if !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if c.Pipeline.Name == "" || c.Pipeline.Mode != "hybrid" || c.Project.Repository == "" {
		return errors.New("pipeline.name e project.repository obrigatórios; mode deve ser hybrid")
	}
	if c.Orchestrator.Provider != "claude-code" || !c.Orchestrator.ReviewRequired || !c.Validation.RequireReview {
		return errors.New("MVP exige revisão Claude explícita")
	}
	if c.Workers.Provider == "claude-code" {
		switch c.Workers.Effort {
		case "", "low", "medium", "high", "xhigh", "max":
		default:
			return errors.New("workers.effort deve ser low, medium, high, xhigh ou max")
		}
		if strings.TrimSpace(c.Workers.Model) == "" {
			return errors.New("workers.model obrigatório para o provider claude-code")
		}
	} else if c.Workers.Model != "" || c.Workers.Effort != "" {
		return errors.New("workers.model e workers.effort só se aplicam ao provider claude-code")
	}
	if (c.Workers.Provider != "codex" && c.Workers.Provider != "claude-code") || c.Workers.Executable == "" || c.Workers.MaxConcurrent < 1 || c.Workers.MaxConcurrent > 32 || c.Workers.TimeoutMinutes < 1 || c.Workers.TimeoutMinutes > 1440 || c.Workers.MaxRetries < 0 || c.Workers.MaxRetries > 20 {
		return errors.New("configuração de workers inválida")
	}
	if c.Workers.Sandbox != "workspace-write" && c.Workers.Sandbox != "read-only" {
		return errors.New("sandbox deve ser workspace-write ou read-only")
	}
	if c.Scheduler.PollSeconds < 1 || c.Scheduler.PollSeconds > 3600 || c.Scheduler.HeartbeatSeconds < 1 || c.Scheduler.HeartbeatSeconds > 3600 || c.Scheduler.LeaseSeconds > 86400 || c.Scheduler.LeaseSeconds < 3*c.Scheduler.HeartbeatSeconds {
		return errors.New("lease deve durar pelo menos três heartbeats; intervalos devem ser positivos")
	}
	if c.Execution.Isolation != "git-worktree" || c.Execution.AutoMerge || !c.Execution.RequireCleanBase || !c.Execution.PreserveFailed || c.Execution.Worktrees == "" {
		return errors.New("MVP exige git-worktree, base limpa, preservação de falhas e auto_merge=false")
	}
	if c.Memory.Provider != "ai-memory" || c.Memory.Executable == "" || c.Memory.TimeoutSeconds < 1 || c.Memory.TimeoutSeconds > 300 || c.Memory.MaxContextBytes < 1024 || c.Memory.MaxContextBytes > 1<<20 || (c.Memory.Required && !c.Memory.Enabled) {
		return errors.New("configuração de memória inválida")
	}
	namePattern := regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
	u, err := url.Parse(c.Memory.URL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !namePattern.MatchString(c.Memory.Workspace) || !namePattern.MatchString(c.Memory.Project) {
		return errors.New("URL ou escopo do AI Memory inválido")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("AI Memory exige HTTPS ou HTTP loopback")
	}
	if c.Database.Driver != "sqlite" || c.Database.Path == "" {
		return errors.New("database deve ser sqlite com path")
	}
	ip := net.ParseIP(c.API.Host)
	if ip == nil || !ip.IsLoopback() || c.API.Port < 1 || c.API.Port > 65535 || c.API.TokenFile == "" {
		return errors.New("API exige IP loopback, porta válida e token_file")
	}
	if c.Logging.Level != "debug" && c.Logging.Level != "info" && c.Logging.Level != "warn" && c.Logging.Level != "error" {
		return errors.New("logging.level inválido")
	}
	if (c.Logging.Format != "json" && c.Logging.Format != "text") || c.Logging.Directory == "" || c.Logging.MaxBytes < 1024 || c.Logging.RetentionDays < 1 || c.Logging.RetentionDays > 36500 {
		return errors.New("configuração de logs inválida")
	}
	if c.Validation.TimeoutSeconds < 1 || c.Validation.TimeoutSeconds > 86400 {
		return errors.New("validation.timeout_seconds inválido")
	}
	for _, cmd := range c.Validation.Commands {
		if len(cmd) == 0 || cmd[0] == "" {
			return errors.New("validações devem ser arrays argv não vazios")
		}
		for _, arg := range cmd {
			if bytes.IndexByte([]byte(arg), 0) >= 0 {
				return fmt.Errorf("argumento inválido em validation.commands")
			}
		}
	}
	return nil
}
