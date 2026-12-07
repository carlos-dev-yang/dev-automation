package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func planningContext(ctx context.Context, tx ports.StateTx, scope domain.InputScope) (*domain.PlanningContext, error) {
	step := scope.Step
	if step.Spec.Kind != domain.StepPlan || step.Ordinal == 0 || scope.Purpose == "evaluate" {
		return nil, nil
	}
	steps, err := tx.ReadSteps(ctx, step.RunID, step.PlanRevision)
	if err != nil {
		return nil, err
	}
	if step.Ordinal < 0 || step.Ordinal >= len(steps) || steps[step.Ordinal].ID != step.ID {
		return nil, domain.ErrConflict
	}
	for _, prior := range steps[:step.Ordinal] {
		if prior.Status != domain.StepAccepted {
			return nil, domain.ErrConflict
		}
	}
	previous := steps[step.Ordinal-1]
	if previous.Spec.Kind != domain.StepPlan || previous.Spec.WorkspaceID != step.Spec.WorkspaceID {
		return nil, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, previous.ID)
	if err != nil {
		return nil, err
	}
	if err := acceptedProgressBatch(ctx, tx, previous, candidate, scope.Plan); err != nil {
		return nil, err
	}
	if candidate.Target.Kind != domain.TargetArtifact || candidate.AttemptID != previous.CurrentAttemptID {
		return nil, domain.ErrConflict
	}
	producer, err := tx.ReadAttempt(ctx, candidate.AttemptID)
	if err != nil {
		return nil, err
	}
	if producer.RunID != step.RunID || producer.StepID != previous.ID || producer.PlanRevision != step.PlanRevision || producer.BatchID != "" || producer.Status != domain.AttemptExited || !producer.CleanupComplete || producer.WorkspaceID != step.Spec.WorkspaceID || producer.Generation != candidate.Generation {
		return nil, domain.ErrConflict
	}
	body, err := tx.ReadArtifact(ctx, candidate.Target.Artifact.ID)
	if err != nil {
		return nil, err
	}
	if body.Hash != candidate.Target.Artifact.ContentHash {
		return nil, domain.ErrEvidenceUnavailable
	}
	return &domain.PlanningContext{Candidate: candidate, Body: body}, nil
}
