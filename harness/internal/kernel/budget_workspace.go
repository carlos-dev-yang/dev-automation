package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func restoreBudgetWorkspace(ctx context.Context, tx ports.StateTx, run domain.Run, step domain.Step) error {
	if step.CurrentAttemptID != "" {
		a, err := tx.ReadAttempt(ctx, step.CurrentAttemptID)
		if err != nil {
			return err
		}
		return restoreWorkspace(ctx, tx, a)
	}
	if step.Spec.WorkspaceID == "" {
		return nil
	}
	w, err := tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
	if err != nil {
		return err
	}
	if w.Mode != "stable_view" {
		return nil
	} // A new worktree Claim reserves its own generation.
	plan, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return err
	}
	// Only reclaim the original, never-issued preparation. A different preparation
	// (even for the same OID) cannot be relabelled as this Run's authority.
	if err := tx.ReclaimUnissuedStableReservation(ctx, w.ID, run.ID, w.Generation); err != nil {
		return err
	}
	w, err = tx.ReadWorkspace(ctx, w.ID)
	if err != nil {
		return err
	}
	_, err = executionSource(ctx, tx, run, w, plan.Plan)
	return err // Any changed source/effect/generation rolls back reservation and resume.
}
