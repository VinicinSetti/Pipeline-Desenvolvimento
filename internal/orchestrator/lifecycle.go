package orchestrator

import (
	"context"
	"errors"

	"github.com/viniciussetti/multi-agent-pipeline/internal/process"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

func (s *Service) Reconcile(ctx context.Context) error {
	active, err := s.Store.Active(ctx)
	if err != nil {
		return err
	}
	for _, e := range active {
		if e.PID == -1 || process.Alive(e.PID) || process.Alive(-e.PID) {
			s.Event("ORPHAN_QUARANTINED", tasks.Task{ID: e.TaskID}, e, errors.New("possível processo ativo; lease preservado e nenhuma retentativa automática"))
			continue
		}
		if err = s.Store.Finish(ctx, e.TaskID, e, errors.New("servidor interrompido; retentativa exige autorização explícita"), false); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) Recover(ctx context.Context, id string, confirmed bool) error {
	if !confirmed {
		return errors.New("confirme que todos os processos da execução já foram encerrados")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.active[id]; ok {
		return errors.New("worker ativo neste servidor; use cancel")
	}
	if s.merging[id] {
		return errors.New("integração ativa neste servidor; aguarde o gate")
	}
	task, err := s.Store.Task(ctx, id)
	if err != nil {
		return err
	}
	if task.Status == tasks.Review || task.Status == tasks.Done {
		op, err := s.Store.RunningMerge(ctx, id)
		if err != nil {
			return err
		}
		if task.Status == tasks.Done {
			return s.Store.FinishMerge(ctx, op.ID, nil)
		}
		return s.Store.FinishMerge(ctx, op.ID, errors.New("integração órfã liberada após confirmação explícita de processos encerrados; solicite merge novamente"))
	}
	e, err := s.Store.Latest(ctx, id)
	if err != nil {
		return err
	}
	if e.PID > 0 && (process.Alive(e.PID) || process.Alive(-e.PID)) {
		return errors.New("PID/grupo ainda ativo; encerre-o e verifique a identidade antes de recuperar")
	}
	return s.Store.Finish(ctx, id, e, errors.New("execução órfã liberada por confirmação explícita; evidências preservadas"), false)
}
