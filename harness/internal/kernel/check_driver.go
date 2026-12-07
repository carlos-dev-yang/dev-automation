package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
	"time"
)

type CheckDriver struct {
	service *Service
	runner  ports.CheckRunner
}

func NewCheckDriver(service *Service, runner ports.CheckRunner) *CheckDriver {
	return &CheckDriver{service: service, runner: runner}
}
func (d *CheckDriver) Execute(ctx context.Context, batch, id string) error {
	request, err := d.request(ctx, batch, id, "pending")
	if err != nil {
		return err
	}
	if _, err := d.service.BeginCheck(ctx, batch, id); err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, time.Duration(request.Spec.TimeoutMillis)*time.Millisecond)
	defer cancel()
	result, err := d.runner.Execute(work, request)
	if err != nil {
		return err
	} // issued effect remains unresolved; never mark cleanup complete.
	return d.record(ctx, batch, result)
}
func (d *CheckDriver) Recover(ctx context.Context, batch, id string) error {
	request, err := d.request(ctx, batch, id, "executing")
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	result, err := d.runner.Recover(work, request)
	if err != nil {
		return err
	}
	return d.record(ctx, batch, result)
}
func (d *CheckDriver) record(ctx context.Context, batch string, result domain.CheckResult) error {
	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return d.service.RecordCheck(record, batch, result)
}
func (d *CheckDriver) request(ctx context.Context, batch, id, state string) (domain.CheckExecution, error) {
	var request domain.CheckExecution
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		b, err := tx.ReadBatch(ctx, batch)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(b.Checks, func(c domain.CheckSpec) bool { return c.ID == id })
		if i < 0 {
			return domain.ErrInvalidRequest
		}
		effect, err := tx.ReadEffect(ctx, checkEffectID(batch, id))
		if err != nil {
			return err
		}
		if effect.State != state {
			return domain.ErrConflict
		}
		step, err := tx.ReadStep(ctx, b.StepID)
		if err != nil {
			return err
		}
		if step.Spec.WorkspaceID == "" {
			return domain.ErrUnsupported
		}
		workspace, err := tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
		if err != nil {
			return err
		}
		if workspace.OwnerRunID != b.RunID || workspace.Generation != b.Generation || workspace.Lifecycle != "active" || workspace.Reservation == "free" {
			return domain.ErrConflict
		}
		request = domain.CheckExecution{OperationKey: string(effect.ID), CWD: workspace.Path, Spec: b.Checks[i], Target: b.Target}
		return nil
	})
	return request, err
}
