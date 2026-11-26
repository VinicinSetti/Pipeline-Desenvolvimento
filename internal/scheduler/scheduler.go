package scheduler

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/viniciussetti/multi-agent-pipeline/internal/logs"
	"github.com/viniciussetti/multi-agent-pipeline/internal/orchestrator"
	"github.com/viniciussetti/multi-agent-pipeline/internal/storage"
)

type Scheduler struct{ Service *orchestrator.Service }

func (s Scheduler) Run(ctx context.Context) error {
	service := s.Service
	if err := service.Reconcile(ctx); err != nil {
		return err
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() {
		ticker := time.NewTicker(time.Duration(service.Config.Scheduler.PollSeconds) * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				op, err := service.Store.ClaimMerge(ctx)
				if errors.Is(err, storage.ErrNotFound) {
					continue
				}
				if err != nil {
					service.Logger.Error("claim integration", "error", err)
					continue
				}
				mergeCtx, cancel := context.WithTimeout(ctx, time.Duration(service.Config.Validation.TimeoutSeconds*2+60)*time.Second)
				mergeErr := service.Merge(mergeCtx, op)
				cancel()
				finishCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
				if err = service.Store.FinishMerge(finishCtx, op.ID, mergeErr); err != nil {
					service.Logger.Error("save integration", "error", err)
				}
				done()
			}
		}
	})
	ticker := time.NewTicker(time.Duration(service.Config.Scheduler.PollSeconds) * time.Second)
	defer ticker.Stop()
	retention := time.NewTicker(time.Hour)
	defer retention.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		if service.Config.Scheduler.Enabled {
			for {
				task, e, err := service.Store.Reserve(ctx, service.Config.Workers.MaxConcurrent, service.Config.Scheduler.LeaseSeconds)
				if errors.Is(err, storage.ErrNotFound) {
					break
				}
				if err != nil {
					if ctx.Err() == nil {
						service.Logger.Error("reserve", "error", err)
					}
					break
				}
				wg.Go(func() { service.Execute(ctx, task, e) })
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-retention.C:
			active, err := service.Store.Active(ctx)
			if err != nil {
				service.Logger.Warn("retention", "error", err)
				continue
			}
			ids := map[string]bool{}
			for _, e := range active {
				ids[e.ID] = true
			}
			if err = logs.Retain(service.Config.Logging.Directory, service.Config.Logging.RetentionDays, ids); err != nil {
				service.Logger.Warn("retention", "error", err)
			}
		}
	}
}
