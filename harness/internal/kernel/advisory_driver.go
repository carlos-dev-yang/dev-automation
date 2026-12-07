package kernel

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func advisoryExecution(p advisoryPayload) domain.CheckExecution {
	return domain.CheckExecution{AdvisoryID: p.Receipt.ID, Resource: p.Resource, PartialHandle: p.Handle, OperationKey: string(p.Receipt.ID), CWD: p.Resource.Worktree.Path, Spec: p.Spec, Target: p.Anchor}
}
func (d *CheckDriver) readAdvisory(ctx context.Context, id domain.EffectID, state string) (advisoryPayload, error) {
	var p advisoryPayload
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if e.State != state {
			return domain.ErrConflict
		}
		p, err = decodeAdvisory(e)
		return err
	})
	return p, err
}
func (d *CheckDriver) ExecuteAdvisory(ctx context.Context, id domain.EffectID) error {
	if cancelled, err := d.cancelInactiveAdvisory(ctx, id); cancelled || err != nil {
		return err
	}
	p, err := d.readAdvisory(ctx, id, "pending")
	if err != nil {
		return err
	}
	owner, ok := d.runner.(ports.CheckCaptureProvider)
	if !ok {
		return domain.ErrUnsupported
	}
	capture, err := owner.DescribeCheckCapture(advisoryExecution(p))
	if err != nil {
		return err
	}
	if d.service.inputs == nil {
		return domain.ErrUnsupported
	}
	if err := d.service.inputs.Verify(ctx, p.Input); err != nil {
		return err
	}
	deadline, err := d.beginAdvisory(ctx, p, capture)
	if err != nil || deadline == 0 {
		return err
	}
	work, cancel := context.WithDeadline(ctx, time.UnixMilli(deadline))
	defer cancel()
	result, err := d.runner.Execute(work, advisoryExecution(p))
	p.Receipt.Status = "executing"
	if err != nil {
		return errors.Join(err, d.advisoryPartial(ctx, p, err))
	}
	return d.recordAdvisory(ctx, p, result)
}

func (d *CheckDriver) cancelInactiveAdvisory(ctx context.Context, id domain.EffectID) (bool, error) {
	var cancelled bool
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if e.Kind != "advisory_check" || e.State != "pending" {
			return domain.ErrConflict
		}
		x, err := readExecution(ctx, tx, e.AttemptID)
		if err != nil {
			return err
		}
		if d.service.canSubmit(x, x.attempt.PlanRevision, x.attempt.Generation) {
			return nil
		}
		cancelled = true
		return tx.SetEffectState(ctx, id, "pending", "cancelled")
	})
	return cancelled, err
}

// AdvanceAdvisory uses the Run's dispatcher slot. Startup recovery never starts
// pending checks, and stale requests are cancelled before candidate capture.
func (d *CheckDriver) AdvanceAdvisory(ctx context.Context, run domain.RunID, recovering bool) (bool, error) {
	effects, err := d.service.store.RunEffects(ctx, run)
	if err != nil {
		return false, err
	}
	for _, e := range effects {
		if e.Kind != "advisory_check" {
			continue
		}
		if e.State == "executing" {
			return true, d.RecoverAdvisory(ctx, e.ID)
		}
		if e.State != "pending" {
			return true, domain.ErrConflict
		}
		if recovering {
			cancelled, err := d.cancelInactiveAdvisory(ctx, e.ID)
			return cancelled, err
		}
		return true, d.ExecuteAdvisory(ctx, e.ID)
	}
	return false, nil
}
func (d *CheckDriver) beginAdvisory(ctx context.Context, p advisoryPayload, capture domain.CheckCapture) (int64, error) {
	var deadline int64
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, p.Receipt.ID)
		if err != nil {
			return err
		}
		current, err := decodeAdvisory(e)
		if err != nil {
			return err
		}
		if e.State != "pending" || !reflect.DeepEqual(current, p) {
			return domain.ErrConflict
		}
		x, err := readExecution(ctx, tx, e.AttemptID)
		if err != nil {
			return err
		}
		if !d.service.canSubmit(x, x.attempt.PlanRevision, p.Generation) {
			return tx.SetEffectState(ctx, e.ID, "pending", "cancelled")
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		w, err := tx.ReadWorkspace(ctx, x.attempt.WorkspaceID)
		if err != nil {
			return err
		}
		resource, err := ownedWorktree(ctx, tx, x.run, w)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(resource, p.Resource) || x.attempt.InputRef != p.Input.ID {
			return domain.ErrConflict
		}
		if !capture.Valid() || capture.AdvisoryID != e.ID || capture.CheckID != p.Spec.ID {
			return domain.ErrConflict
		}
		now := d.service.now().UTC().UnixMilli()
		deadline = min(x.attempt.Deadline, now+min(p.Spec.TimeoutMillis, int64(30000)))
		if err := tx.InsertResource(ctx, domain.Resource{ID: "check:" + string(e.ID), OwnerRunID: e.RunID, EffectID: e.ID, Kind: "check_capture", Ownership: "exclusive", CleanupPhase: "post_run", State: "present", Version: 1, Check: &capture}); err != nil {
			return err
		}
		e.State, e.ExecutionTries, e.ManagementDeadline = "executing", 1, deadline
		return tx.WriteManagedEffect(ctx, e, "pending")
	})
	return deadline, err
}
func (d *CheckDriver) RecoverAdvisory(ctx context.Context, id domain.EffectID) error {
	p, err := d.readAdvisory(ctx, id, "executing")
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	defer cancel()
	result, err := d.runner.Recover(work, advisoryExecution(p))
	if err != nil {
		return err
	}
	return d.recordAdvisory(ctx, p, result)
}
func (d *CheckDriver) advisoryPartial(ctx context.Context, p advisoryPayload, cause error) error {
	var partial partialExecution
	if !errors.As(cause, &partial) {
		return nil
	}
	h := partial.PartialExecutionHandle()
	if h.StartIdentity == "" || h.PID <= 0 || h.PID != h.GroupID {
		return nil
	}
	record, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	return d.service.store.Transact(record, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(record, p.Receipt.ID)
		if err != nil {
			return err
		}
		current, err := decodeAdvisory(e)
		if err != nil {
			return err
		}
		if e.State != "executing" || !reflect.DeepEqual(current, p) {
			return domain.ErrConflict
		}
		current.Handle = h
		raw, err := domain.EncodeStrict(current)
		if err != nil {
			return err
		}
		e.Payload = string(raw)
		return tx.WriteManagedEffect(record, e, "executing")
	})
}
func (d *CheckDriver) recordAdvisory(ctx context.Context, p advisoryPayload, result domain.CheckResult) error {
	if !result.Advisory || result.Target.Valid() || !result.Verdict.Valid() || result.ID != p.Spec.ID || result.DefinitionHash != p.Spec.DefinitionHash {
		return domain.ErrInvalidRequest
	}
	record, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	if err := d.service.verifyEvidence(record, result.Output); err != nil {
		return err
	}
	return d.service.store.Transact(record, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(record, p.Receipt.ID)
		if err != nil {
			return err
		}
		current, err := decodeAdvisory(e)
		if err != nil {
			return err
		}
		// The state supplied by readAdvisory reflects the claimed effect.
		p.Receipt.Status = "executing"
		if e.State != "executing" || !reflect.DeepEqual(current, p) {
			return domain.ErrConflict
		}
		current.Receipt.Status, current.Receipt.Result = "succeeded", &result
		raw, err := domain.EncodeStrict(current)
		if err != nil {
			return err
		}
		e.State, e.Payload = "succeeded", string(raw)
		if err := tx.PutArtifact(record, result.Output); err != nil {
			return err
		}
		if err := tx.WriteManagedEffect(record, e, "executing"); err != nil {
			return err
		}
		return tx.AppendEvent(record, domain.Event{RunID: e.RunID, Kind: "check.advisory_collected", EntityID: string(e.ID), Payload: string(result.Verdict), CreatedAt: d.service.now().UTC().UnixMilli()})
	})
}
