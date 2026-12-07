package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// A deterministic allocation failure pauses the Run without erasing the Step's
// progress or releasing a workspace that already contains work.
func (s *Service) suspendAllocation(ctx context.Context, expected domain.Run, step domain.Step, reason, code string) error {
	if step.CurrentAttemptID == "" {
		return s.suspendUnstarted(ctx, expected, reason, code)
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, step.CurrentAttemptID)
		if err != nil {
			return err
		}
		if !x.current() || x.run.Version != expected.Version || x.step.Version != step.Version || x.run.CancelRequested || x.run.Status != domain.RunActive || (step.Status != domain.StepReady && step.Status != domain.StepVerifying) {
			return domain.ErrConflict
		}
		attempts, err := tx.Attempts(ctx, x.run.ID)
		if err != nil {
			return err
		}
		for _, a := range attempts {
			if (a.Status != domain.AttemptExited && a.Status != domain.AttemptFailed && a.Status != domain.AttemptCancelled) || !a.CleanupComplete {
				return domain.ErrConflict
			}
		}
		unsafe, err := tx.HasUnsafeEffects(ctx, x.run.ID)
		if err != nil {
			return err
		}
		if unsafe {
			return domain.ErrConflict
		}
		if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := domain.CheckRunTransition(x.run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: reason}); err != nil {
			return err
		}
		x.run.Status = domain.RunWaiting
		x.run.WaitReason = reason
		if err := tx.CASRun(ctx, x.run, x.run.Version); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "allocation.suspended", EntityID: string(step.ID), Payload: code, CreatedAt: s.now().UTC().UnixMilli()})
	})
}
