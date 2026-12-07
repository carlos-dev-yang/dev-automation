package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (d *ExecutionDriver) registerRuntime(ctx context.Context, effect domain.EffectID, request *domain.StartRequest) error {
	spec, err := d.executor.DescribeRuntime(*request)
	if err != nil {
		return err
	}
	spec.OwnerToken, err = newID()
	if err != nil {
		return err
	}
	if !spec.Valid() || spec.AttemptID != request.AttemptID || spec.OperationKey != request.OperationKey {
		return domain.ErrConflict
	}
	r := domain.Resource{ID: "execution:" + string(request.AttemptID), OwnerRunID: request.RunID, EffectID: effect, Kind: "local_execution", Ownership: "exclusive", CleanupPhase: "post_run", State: "creating", Version: 1, Runtime: &spec}
	err = d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, request.AttemptID)
		if err != nil {
			return err
		}
		e, err := tx.ReadEffect(ctx, effect)
		if err != nil {
			return err
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.attempt.Status != domain.AttemptStarting || e.State != "executing" || e.AttemptID != x.attempt.ID {
			return domain.ErrConflict
		}
		return tx.InsertResource(ctx, r)
	})
	if err == nil {
		request.Runtime = &r
	}
	return err
}
func recordRuntimeOutcome(ctx context.Context, tx ports.StateTx, id domain.AttemptID, outcome string) error {
	r, err := tx.ReadResource(ctx, "execution:"+string(id))
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	} // Pure lifecycle callers may have no OS resource provider.
	if err != nil {
		return err
	}
	if r.State != "creating" {
		return domain.ErrConflict
	}
	r.State = "unknown"
	if outcome == "started" {
		r.State = "present"
	}
	return tx.CASResource(ctx, r, r.Version)
}
