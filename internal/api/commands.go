package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/viniciussetti/multi-agent-pipeline/internal/orchestrator"
	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

type IDInput struct {
	TaskID string `json:"task_id"`
}
type ListInput struct {
	Status tasks.Status `json:"status,omitempty"`
	Limit  int          `json:"limit,omitempty"`
	Offset int          `json:"offset,omitempty"`
}
type ResultInput struct {
	ID string `json:"id"`
}
type ReviewInput struct {
	TaskID   string `json:"task_id"`
	Decision string `json:"decision"`
	Feedback string `json:"feedback"`
}
type RetryInput struct {
	TaskID   string `json:"task_id"`
	Feedback string `json:"feedback,omitempty"`
}
type RecoverInput struct {
	TaskID                string `json:"task_id"`
	ConfirmProcessStopped bool   `json:"confirm_process_stopped"`
}

func decode(b []byte, out any) error {
	if len(b) == 0 {
		b = []byte("{}")
	}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return errors.New("objeto JSON obrigatório")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return errors.New("JSON deve conter um único objeto")
	}
	return nil
}
func validTaskID(id string) error {
	if !tasks.ValidID(id) {
		return errors.New("task_id inválido")
	}
	return nil
}
func Command(ctx context.Context, s *orchestrator.Service, name string, b []byte) (any, error) {
	switch name {
	case "pipeline_create_task":
		var in tasks.CreateInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		return s.Create(ctx, in)
	case "pipeline_list_tasks":
		var in ListInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if in.Limit == 0 {
			in.Limit = 50
		}
		return s.Store.List(ctx, in.Status, in.Limit, in.Offset)
	case "pipeline_get_status":
		var in struct{}
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		return s.Status(ctx)
	case "pipeline_dispatch":
		var in struct{}
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if err := s.Dispatch(ctx); err != nil {
			return nil, err
		}
		return map[string]string{"status": "dispatched"}, nil
	case "pipeline_get_result":
		var in ResultInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if !tasks.ValidID(in.ID) {
			return nil, errors.New("id inválido")
		}
		if strings.HasPrefix(in.ID, "MERGE-") {
			return s.Store.Operation(ctx, in.ID)
		}
		return s.Store.Execution(ctx, in.ID)
	case "pipeline_review_task":
		var in ReviewInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if err := validTaskID(in.TaskID); err != nil {
			return nil, err
		}
		if err := s.Review(ctx, in.TaskID, in.Decision, in.Feedback); err != nil {
			return nil, err
		}
		return s.Store.Task(ctx, in.TaskID)
	case "pipeline_retry_task":
		var in RetryInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if err := validTaskID(in.TaskID); err != nil {
			return nil, err
		}
		if err := s.Retry(ctx, in.TaskID, in.Feedback); err != nil {
			return nil, err
		}
		return s.Store.Task(ctx, in.TaskID)
	case "pipeline_recover_task":
		var in RecoverInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if err := validTaskID(in.TaskID); err != nil {
			return nil, err
		}
		if err := s.Recover(ctx, in.TaskID, in.ConfirmProcessStopped); err != nil {
			return nil, err
		}
		return s.Store.Task(ctx, in.TaskID)
	case "pipeline_get_task", "pipeline_get_diff", "pipeline_cancel_task", "pipeline_merge_task":
		var in IDInput
		if err := decode(b, &in); err != nil {
			return nil, err
		}
		if err := validTaskID(in.TaskID); err != nil {
			return nil, err
		}
		switch name {
		case "pipeline_get_task":
			t, err := s.Store.Task(ctx, in.TaskID)
			if err != nil {
				return nil, err
			}
			e, err := s.Store.Executions(ctx, in.TaskID)
			if err != nil {
				return nil, err
			}
			operations, err := s.Store.Operations(ctx, in.TaskID)
			return map[string]any{"task": t, "executions": e, "operations": operations}, err
		case "pipeline_get_diff":
			diff, err := s.Diff(ctx, in.TaskID)
			return map[string]string{"diff": diff}, err
		case "pipeline_cancel_task":
			if err := s.Cancel(ctx, in.TaskID); err != nil {
				return nil, err
			}
			return map[string]string{"task_id": in.TaskID, "status": "cancellation_requested"}, nil
		case "pipeline_merge_task":
			return s.RequestMerge(ctx, in.TaskID)
		}
	}
	return nil, errors.New("ferramenta desconhecida")
}
