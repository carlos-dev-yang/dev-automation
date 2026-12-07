package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

// Only an accepted predecessor, with its finished verification, may advance the
// delta baseline. Worker reports and current HEAD never grant this authority.
func acceptedProgress(ctx context.Context, tx ports.StateTx, step domain.Step, plan domain.Plan) (*domain.Candidate, error) {
	if !step.Spec.Mutable || step.Ordinal == 0 {
		return nil, nil
	}
	steps, err := tx.ReadSteps(ctx, step.RunID, step.PlanRevision)
	if err != nil {
		return nil, err
	}
	if step.Ordinal < 0 || step.Ordinal >= len(steps) || steps[step.Ordinal].ID != step.ID {
		return nil, domain.ErrConflict
	}
	var progress *domain.Candidate
	for _, previous := range steps[:step.Ordinal] {
		if previous.Status != domain.StepAccepted {
			return nil, domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, previous.ID)
		if err != nil {
			return nil, err
		}
		if err := acceptedProgressBatch(ctx, tx, previous, candidate, plan); err != nil {
			return nil, err
		}
		if candidate.Target.Kind != domain.TargetCommit {
			continue
		}
		if previous.Spec.WorkspaceID != step.Spec.WorkspaceID {
			return nil, domain.ErrConflict
		}
		if err := evaluatorCandidateSource(ctx, tx, previous, candidate); err != nil {
			return nil, err
		}
		producer, err := tx.ReadAttempt(ctx, candidate.AttemptID)
		if err != nil {
			return nil, err
		}
		if producer.RunID != step.RunID || producer.PlanRevision != step.PlanRevision || producer.BatchID != "" || producer.Status != domain.AttemptExited || !producer.CleanupComplete || producer.WorkspaceID != step.Spec.WorkspaceID || producer.Generation != candidate.Generation {
			return nil, domain.ErrConflict
		}
		progress = &candidate
	}
	return progress, nil
}

func acceptedProgressBatch(ctx context.Context, tx ports.StateTx, step domain.Step, candidate domain.Candidate, plan domain.Plan) error {
	batch, err := tx.ReadBatch(ctx, step.CurrentBatchID)
	if err != nil {
		return err
	}
	if candidate.StepID != step.ID || candidate.PlanRevision != step.PlanRevision || !candidate.Target.Valid() || batch.RunID != step.RunID || batch.StepID != step.ID || batch.PlanRevision != step.PlanRevision || batch.Generation != candidate.Generation || batch.ContractHash != plan.ContractHash || batch.Status != "finished" || batch.Result.Result != domain.Pass || !batch.Target.Equal(candidate.Target) {
		return domain.ErrConflict
	}
	return nil
}
func recheckCaptureContext(ctx context.Context, tx ports.StateTx, x executionState, observed domain.CandidateObservation) error {
	plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
	if err != nil {
		return err
	}
	progress, err := acceptedProgress(ctx, tx, x.step, plan.Plan)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(progress, observed.Progress) {
		return domain.ErrConflict
	}
	planning, err := planningContext(ctx, tx, domain.InputScope{Step: x.step, Plan: plan.Plan, Purpose: x.attempt.Purpose})
	if err != nil {
		return err
	}
	if !planning.Equal(observed.PlanningContext) {
		return domain.ErrConflict
	}
	return nil
}
