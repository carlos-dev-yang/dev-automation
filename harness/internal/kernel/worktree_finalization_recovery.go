package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (d *FinalizationDriver) recoverWorktree(ctx context.Context, id domain.RunID, r domain.Resource) error {
	for _, key := range []string{preserveKey(r.ID), removeWorktreeKey(r.ID)} {
		var grant worktreeGrant
		err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
			run, err := tx.ReadRun(ctx, id)
			if err != nil {
				return err
			}
			if !run.Status.Terminal() {
				return domain.ErrConflict
			}
			final, err := tx.ReadFinalization(ctx, id)
			if err != nil {
				return err
			}
			e, err := tx.ReadEffectByKey(ctx, key)
			if errors.Is(err, domain.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if e.State != "executing" {
				return nil
			}
			var payload worktreeCleanupPayload
			if err := domain.DecodeStrict([]byte(e.Payload), &payload); err != nil {
				return err
			}
			resource, err := tx.ReadResource(ctx, r.ID)
			if err != nil {
				return err
			}
			if err := matchWorktreeCleanup(e, payload, resource); err != nil {
				return err
			}
			grant = worktreeGrant{effect: e, payload: payload, parent: final.EffectID}
			return nil
		})
		if err != nil {
			return err
		}
		if grant.effect.ID == "" {
			continue
		}
		result := grant.payload.Result
		work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 10*time.Second)
		if grant.effect.Kind == "preserve_result" {
			if d.preserver == nil {
				err = domain.ErrUnsupported
			} else {
				result, err = d.preserver.ObservePreserved(work, grant.payload.Request)
			}
		} else {
			err = d.verifyPreservation(work, grant.payload.Request, result)
			if err == nil {
				if d.workspace == nil {
					err = domain.ErrUnsupported
				} else {
					err = d.workspace.ObserveRemoved(work, grant.payload.Request.Resource, grant.payload.Request.ExpectedTip)
				}
			}
		}
		cancel()
		// An unsuccessful observation is persisted as a failed spent try. Recovery
		// itself succeeds when that outcome is recorded; dispatch applies the budget.
		record, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
		if err == nil {
			err = d.verifyPreservation(record, grant.payload.Request, result)
		}
		recordErr := d.recordWorktree(record, grant, result, err)
		done()
		if recordErr != nil {
			return recordErr
		}
	}
	return nil
}

func worktreeFinalizationProgress(ctx context.Context, tx ports.StateTx, r domain.Resource, parent domain.Effect, now int64) (bool, int64, string, error) {
	run, err := tx.ReadRun(ctx, r.OwnerRunID)
	if err != nil {
		return false, 0, "", err
	}
	if run.Status != domain.RunDone {
		return false, 0, "result_decision_required", nil
	}
	e, err := tx.ReadEffectByKey(ctx, preserveKey(r.ID))
	if errors.Is(err, domain.ErrNotFound) {
		return false, 0, "result_preservation_required", nil
	}
	if err != nil {
		return false, 0, "", err
	}
	if e.State == "succeeded" {
		e, err = tx.ReadEffectByKey(ctx, removeWorktreeKey(r.ID))
		if errors.Is(err, domain.ErrNotFound) {
			if now >= parent.ManagementDeadline {
				return false, 0, "cleanup_deadline_exhausted", nil
			}
			return true, 0, "", nil
		}
		if err != nil {
			return false, 0, "", err
		}
		if e.State == "succeeded" {
			var p worktreeCleanupPayload
			if err := domain.DecodeStrict([]byte(e.Payload), &p); err != nil {
				return false, 0, "", err
			}
			return branchCleanupProgress(ctx, tx, r, p.Request.ExpectedTip, parent, now)
		}
	}
	if now >= parent.ManagementDeadline {
		return false, 0, "cleanup_deadline_exhausted", nil
	}
	if e.State == "executing" && e.ManagementDeadline > 0 && now >= e.ManagementDeadline {
		return false, 0, "cleanup_recovery_required", nil
	}
	if e.State == "executing" || e.State == "pending" {
		return true, 0, "", nil
	}
	if e.State == "failed" && e.ExecutionTries < e.CleanupAttemptLimit() && now < e.ManagementDeadline {
		return true, e.NextEligibleAt, "", nil
	}
	return false, 0, "cleanup_blocked", nil
}
