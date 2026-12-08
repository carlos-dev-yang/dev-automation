package evolution

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// Confirmation and allocation serialize on StateTx. A hypothesis may be
// recorded during work, but a confirmed skill hold starts at a collected boundary.
func holdSkillReviewAtBoundary(ctx context.Context, tx ports.StateTx, f domain.EvolutionFinding, c domain.FindingReviewCommand) error {
	if c.Disposition != "confirmed" || c.Cause != "skill" || f.Source.RunID == "" {
		return nil
	}
	run, err := tx.ReadRun(ctx, f.Source.RunID)
	if err != nil {
		return err
	}
	if run.Request.Actor != f.Owner || run.Request.ProjectID != f.ProjectID {
		return domain.ErrUnauthorized
	}
	if run.Status.Terminal() {
		return nil
	}
	attempts, err := tx.Attempts(ctx, run.ID)
	if err != nil {
		return err
	}
	for _, a := range attempts {
		if (a.Status != domain.AttemptExited && a.Status != domain.AttemptFailed && a.Status != domain.AttemptCancelled) || !a.CleanupComplete {
			return domain.ErrConflict
		}
	}
	unsafe, err := tx.HasUnsafeEffects(ctx, run.ID)
	if err != nil {
		return err
	}
	if unsafe {
		return domain.ErrConflict
	}
	// Preserve the need for explicit resume even if the diagnosis is corrected
	// before the dispatcher observes it. Version changes invalidate stale approvals.
	return tx.CASRun(ctx, run, run.Version)
}
