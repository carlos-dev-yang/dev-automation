package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// A deterministic allocation failure pauses the Run without erasing the Step's
// progress or releasing a workspace that already contains work.
func (s *Service) suspendAllocation(ctx context.Context, expected domain.Run, step domain.Step, reason, code string, failure error) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, expected.ID)
		if err != nil {
			return err
		}
		current, err := tx.ReadStep(ctx, step.ID)
		if err != nil {
			return err
		}
		if run.Version != expected.Version || current.Version != step.Version || current.RunID != run.ID || current.PlanRevision != run.PlanRevision || run.CancelRequested || run.Status != domain.RunActive || (current.Status != domain.StepReady && current.Status != domain.StepVerifying) {
			return domain.ErrConflict
		}
		if err := allocationQuiescent(ctx, tx, run.ID, failure); err != nil {
			return err
		}
		if current.CurrentAttemptID != "" {
			x, err := readExecution(ctx, tx, current.CurrentAttemptID)
			if err != nil {
				return err
			}
			if !x.current() {
				return domain.ErrConflict
			}
			if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
				return err
			}
		} else {
			if err := tx.ReleaseStableReservations(ctx, run.ID); err != nil {
				return err
			}
		}
		if err := domain.CheckRunTransition(run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: reason}); err != nil {
			return err
		}
		if err := s.recordBudgetWait(ctx, tx, run, current, failure); err != nil {
			return err
		}
		run.Status = domain.RunWaiting
		run.WaitReason = reason
		if err := tx.CASRun(ctx, run, run.Version); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "allocation.suspended", EntityID: string(step.ID), Payload: code, CreatedAt: s.now().UTC().UnixMilli()})
	})
}

// A recovery cap wait grants no execution. Closed historical starts can remain
// in the ledger; they need evidence revalidation only before a new allocation.
func allocationQuiescent(ctx context.Context, tx ports.StateTx, id domain.RunID, failure error) error {
	if errors.Is(failure, domain.ErrRecoveryExhausted) {
		_, err := developmentQuiescent(ctx, tx, id)
		return err
	}
	return quiescentRun(ctx, tx, id)
}
