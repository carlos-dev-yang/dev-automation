package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

// A gate inherits its predecessor's producer; assigning that Attempt to the
// gate would falsely turn it into a worker step. Recheck the original source.
func evaluatorCandidateSource(ctx context.Context, tx ports.StateTx, step domain.Step, candidate domain.Candidate) error {
	if step.Spec.Kind != domain.StepGate {
		if candidate.AttemptID != step.CurrentAttemptID {
			return domain.ErrConflict
		}
		return nil
	}
	if step.CurrentAttemptID != "" || step.Ordinal <= 0 {
		return domain.ErrConflict
	}
	steps, err := tx.ReadSteps(ctx, step.RunID, step.PlanRevision)
	if err != nil {
		return err
	}
	if step.Ordinal >= len(steps) || steps[step.Ordinal].ID != step.ID {
		return domain.ErrConflict
	}
	for _, previous := range steps[:step.Ordinal] {
		if previous.Status != domain.StepAccepted {
			return domain.ErrConflict
		}
	}
	original, err := tx.ReadCandidate(ctx, steps[step.Ordinal-1].ID)
	if err != nil {
		return err
	}
	original.StepID = step.ID
	if !reflect.DeepEqual(original, candidate) {
		return domain.ErrConflict
	}
	producer, err := tx.ReadAttempt(ctx, candidate.AttemptID)
	if err != nil {
		return err
	}
	if producer.RunID != step.RunID || producer.PlanRevision != step.PlanRevision || producer.BatchID != "" || producer.Status != domain.AttemptExited || !producer.CleanupComplete || producer.WorkspaceID != step.Spec.WorkspaceID || producer.Generation != candidate.Generation {
		return domain.ErrConflict
	}
	return nil
}
