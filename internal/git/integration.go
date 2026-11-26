package git

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

// PrepareIntegration never changes the destination. Conflict artifacts remain inspectable.
func (r *Repository) PrepareIntegration(ctx context.Context, e tasks.Execution, allowCommits bool, validate func(string) error) (string, error) {
	if !allowCommits {
		return "", errors.New("integration exige execution.allow_commits=true; pipeline init não autoriza commits por padrão")
	}
	if !e.Approved {
		return "", errors.New("revisão não aprovada")
	}
	if err := r.Clean(ctx); err != nil {
		return "", err
	}
	head, tree, err := r.Snapshot(ctx, e)
	if err != nil {
		return "", err
	}
	if head != e.HeadCommit || tree != e.Tree {
		return "", errors.New("conteúdo mudou após revisão; execute novamente e solicite nova revisão")
	}
	target, err := Run(ctx, r.Path, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	// Commit creation is enabled only by the trusted local configuration and explicit merge request.
	commit, err := Run(ctx, e.WorktreePath, "commit-tree", tree, "-p", head, "-m", "pipeline: "+e.TaskID+" "+e.ID)
	if err != nil {
		return "", err
	}
	branch := "pipeline/integration/" + tasks.ID("GATE")
	path := filepath.Join(r.Root, tasks.ID("GATE"))
	if _, err = Run(ctx, r.Path, "worktree", "add", "-b", branch, path, target); err != nil {
		return "", err
	}
	if _, err = Run(ctx, path, "merge", "--no-edit", "--no-ff", commit); err != nil {
		return "", fmt.Errorf("conflito; candidato preservado em %s: %w", path, err)
	}
	if err = validate(path); err != nil {
		return "", fmt.Errorf("validação de integração falhou; candidato preservado em %s: %w", path, err)
	}
	if out, e := Run(ctx, path, "status", "--porcelain"); e != nil || out != "" {
		return "", errors.New("validação alterou o candidato de integração")
	}
	integration, err := Run(ctx, path, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if err = r.Clean(ctx); err != nil {
		return "", err
	}
	current, err := Run(ctx, r.Path, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if current != target {
		return "", errors.New("destino avançou durante a validação; solicite integração novamente")
	}
	return integration, nil
}
func (r *Repository) ApplyIntegration(ctx context.Context, commit string) error {
	if err := r.Clean(ctx); err != nil {
		return err
	}
	_, err := Run(ctx, r.Path, "merge", "--ff-only", commit)
	return err
}
func (r *Repository) Contains(ctx context.Context, commit string) bool {
	_, err := Run(ctx, r.Path, "merge-base", "--is-ancestor", commit, "HEAD")
	return err == nil
}

// SealTask advances only the owned task ref to the commit already integrated.
// Index and working files stay untouched; a clean checkout can then be removed safely.
func (r *Repository) SealTask(ctx context.Context, e tasks.Execution, integration string) error {
	if err := r.Verify(ctx, e); err != nil {
		return err
	}
	taskCommit, err := Run(ctx, r.Path, "rev-parse", integration+"^2")
	if err != nil {
		return err
	}
	tree, err := Run(ctx, r.Path, "rev-parse", taskCommit+"^{tree}")
	if err != nil {
		return err
	}
	if tree != e.Tree {
		return errors.New("commit integrado diverge do conteúdo revisado")
	}
	head, currentTree, err := r.Snapshot(ctx, e)
	if err != nil {
		return err
	}
	if currentTree != e.Tree {
		return errors.New("worktree mudou durante integração; alterações preservadas")
	}
	if head == taskCommit {
		return nil
	}
	if head != e.HeadCommit {
		return errors.New("branch da tarefa avançou durante integração")
	}
	_, err = Run(ctx, r.Path, "update-ref", "refs/heads/"+e.Branch, taskCommit, e.HeadCommit)
	return err
}
func (r *Repository) Remove(ctx context.Context, e tasks.Execution) error {
	if err := r.Verify(ctx, e); err != nil {
		return err
	}
	// No --force: Git refuses to delete an unclean checkout. Retain task branches.
	out, err := Run(ctx, e.WorktreePath, "status", "--porcelain")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		return errors.New("worktree possui alterações não recuperadas; preservado")
	}
	_, err = Run(ctx, r.Path, "worktree", "remove", e.WorktreePath)
	return err
}
