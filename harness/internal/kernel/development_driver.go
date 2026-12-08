package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (d *RunDriver) beginStep(ctx context.Context, step domain.Step) error {
	if step.Spec.Kind == domain.StepGate {
		_, err := d.service.BeginVerification(ctx, step.ID)
		return err
	}
	_, err := d.service.Claim(ctx, step.ID)
	return err
}

func (d *RunDriver) advanceDevelopmentPlan(ctx context.Context, run domain.Run) error {
	err := d.prepareDevelopmentPlan(ctx, run)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return d.service.blockDevelopmentActivation(ctx, run, preparationBlockCode(err))
}

func (d *RunDriver) prepareDevelopmentPlan(ctx context.Context, run domain.Run) error {
	review, err := d.service.ReadDevelopmentReview(ctx, run.ID, run.Request.Actor)
	if err != nil {
		return err
	}
	if review.ApprovalMode == "owner" {
		_, err := d.service.AwaitDevelopmentApproval(ctx, run.ID)
		return err
	}
	// Empty actor uses the original within_scope policy; it never impersonates
	// the request owner or replaces the exact Gate 0 approval target.
	_, err = d.service.ActivateDevelopment(ctx, run.ID, "", domain.DevelopmentCommand{
		CommandID: "auto:" + review.Source.GateBatchID, ExpectedVersion: review.RunVersion,
		GateBatchID: review.Source.GateBatchID, GateBatchVersion: review.Source.GateBatchVersion,
		Target: review.Source.Blueprint.Candidate.Target,
	})
	return err
}
