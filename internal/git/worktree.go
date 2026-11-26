package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

type Repository struct{ Path, Root, Target string }

func Run(ctx context.Context, dir string, args ...string) (string, error) {
	var out bytes.Buffer
	w := &process.LimitedWriter{W: &out, Left: 4 << 20}
	argv := append([]string{"--no-pager", "-c", "core.hooksPath=/dev/null"}, args...)
	_, err := process.Run(ctx, dir, nil, w, w, nil, "git", argv...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(out.String()))
	}
	if w.Left == 0 {
		return "", errors.New("saída Git atingiu limite de 4 MiB; inspecione o snapshot localmente")
	}
	return strings.TrimSpace(out.String()), nil
}
func Open(ctx context.Context, path, root, target string) (*Repository, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	top, err := Run(ctx, path, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, errors.New("project.repository deve ser um repositório Git com commit inicial")
	}
	actual, err := filepath.EvalSymlinks(top)
	if err != nil || actual != path {
		return nil, errors.New("project.repository deve apontar para a raiz do checkout")
	}
	if _, err = Run(ctx, path, "rev-parse", "--verify", "HEAD"); err != nil {
		return nil, err
	}
	branch, err := Run(ctx, path, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return nil, errors.New("checkout principal não pode estar detached")
	}
	if target == "" {
		target = branch
	}
	if branch != target {
		return nil, errors.New("checkout principal não está na branch de destino")
	}
	if _, err = Run(ctx, path, "check-ref-format", "--branch", target); err != nil {
		return nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(path, root)
	if err != nil {
		return nil, err
	}
	if rel == "." {
		return nil, errors.New("worktrees não podem ocupar a raiz do projeto")
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		tracked, err := Run(ctx, path, "ls-files", "--", rel)
		if err != nil {
			return nil, err
		}
		if tracked != "" {
			return nil, errors.New("diretório de worktrees contém caminhos versionados")
		}
		if _, err = Run(ctx, path, "check-ignore", "--quiet", "--", rel+"/"); err != nil {
			return nil, errors.New("adicione o diretório de worktrees ao .gitignore antes de iniciar")
		}
	}
	return &Repository{Path: path, Root: root, Target: target}, nil
}
func (r *Repository) Clean(ctx context.Context) error {
	out, err := Run(ctx, r.Path, "status", "--porcelain")
	if err != nil {
		return err
	}
	if out != "" {
		return errors.New("checkout principal possui alterações; preserve-as antes de despachar/integrar")
	}
	branch, err := Run(ctx, r.Path, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	if branch != r.Target {
		return errors.New("branch de destino mudou")
	}
	return nil
}
func (r *Repository) PathFor(id string) (string, error) {
	if !tasks.ValidID(id) {
		return "", errors.New("identificador de worktree inválido")
	}
	path := filepath.Join(r.Root, id)
	resolved, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	if resolved != r.Root {
		return "", errors.New("worktree fora da raiz autorizada")
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("worktree não pode ser symlink")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return path, nil
}
func (r *Repository) Create(ctx context.Context, t tasks.Task, e *tasks.Execution, previous *tasks.Execution) error {
	if err := r.Clean(ctx); err != nil {
		return err
	}
	base, err := Run(ctx, r.Path, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	var tree string
	if previous != nil && previous.WorktreePath != "" {
		if err = r.Verify(ctx, *previous); err != nil {
			return fmt.Errorf("tentativa anterior preservada exige inspeção: %w", err)
		}
		base, tree, err = r.Snapshot(ctx, *previous)
		if err != nil {
			return err
		}
	}
	path, err := r.PathFor(e.ID)
	if err != nil {
		return err
	}
	branch := "pipeline/" + t.ID + "/" + e.ID
	if _, err = Run(ctx, r.Path, "worktree", "add", "-b", branch, path, base); err != nil {
		return err
	}
	e.BaseCommit, e.HeadCommit, e.Branch, e.WorktreePath = base, base, branch, path
	if tree != "" {
		if _, err = Run(ctx, path, "read-tree", "--reset", "-u", tree); err != nil {
			return err
		}
	}
	return nil
}
func (r *Repository) Verify(ctx context.Context, e tasks.Execution) error {
	expected, err := r.PathFor(e.ID)
	if err != nil {
		return err
	}
	if expected != e.WorktreePath {
		return errors.New("caminho do worktree divergente")
	}
	resolved, err := filepath.EvalSymlinks(e.WorktreePath)
	if err != nil || resolved != expected {
		return errors.New("worktree inválido ou substituído")
	}
	branch, err := Run(ctx, e.WorktreePath, "symbolic-ref", "--short", "HEAD")
	if err != nil || branch != e.Branch {
		return errors.New("branch do worktree divergente")
	}
	common, err := Run(ctx, e.WorktreePath, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	mainCommon, err := Run(ctx, r.Path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if common != mainCommon {
		return errors.New("worktree pertence a outro repositório")
	}
	return nil
}

// Snapshot stages only the dedicated task checkout; no commit is created here.
func (r *Repository) Snapshot(ctx context.Context, e tasks.Execution) (string, string, error) {
	if err := r.Verify(ctx, e); err != nil {
		return "", "", err
	}
	if _, err := Run(ctx, e.WorktreePath, "add", "--all"); err != nil {
		return "", "", err
	}
	tree, err := Run(ctx, e.WorktreePath, "write-tree")
	if err != nil {
		return "", "", err
	}
	head, err := Run(ctx, e.WorktreePath, "rev-parse", "HEAD")
	return head, tree, err
}
func (r *Repository) Diff(ctx context.Context, e tasks.Execution) (string, error) {
	if e.Tree == "" {
		return "", errors.New("snapshot ainda indisponível")
	}
	return Run(ctx, r.Path, "diff", "--no-ext-diff", "--no-textconv", e.BaseCommit, e.Tree, "--")
}
func (r *Repository) Lock(ctx context.Context, name string) (*os.File, error) {
	dir, err := Run(ctx, r.Path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("outro serviço/operação já controla este repositório")
	}
	return f, nil
}
func Unlock(f *os.File) {
	if f != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
}
