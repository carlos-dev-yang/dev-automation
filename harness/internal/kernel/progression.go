package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// AdvancePlan exposes one successor only after every preceding step was accepted.
func (s *Service) AdvancePlan(ctx context.Context, id domain.RunID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Status != domain.RunActive || run.CancelRequested {
			return domain.ErrConflict
		}
		steps, err := tx.ReadSteps(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		for i, step := range steps {
			if step.Status == domain.StepAccepted {
				continue
			}
			if step.Status != domain.StepPending || i == 0 {
				return domain.ErrConflict
			}
			if step.Spec.Kind == domain.StepGate {
				previous := steps[i-1]
				if previous.Spec.WorkspaceID != step.Spec.WorkspaceID {
					return domain.ErrInvalidRequest
				}
				candidate, err := tx.ReadCandidate(ctx, previous.ID)
				if err != nil {
					return err
				}
				candidate.StepID = step.ID
				if err := tx.PutCandidate(ctx, candidate); err != nil {
					return err
				}
			}
			if err := domain.CheckStepTransition(step.Spec.Kind, step.Status, domain.StepReady, domain.TransitionFacts{PlanReady: true, DependenciesReady: true}); err != nil {
				return err
			}
			step.Status = domain.StepReady
			return tx.CASStep(ctx, step, step.Version)
		}
		return domain.ErrConflict
	})
}
func verificationAuthorized(ctx context.Context, tx ports.StateTx, x executionState) error {
	if x.run.CancelRequested || x.run.Status != domain.RunActive || x.run.PlanRevision != x.step.PlanRevision || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete {
		return domain.ErrConflict
	}
	if x.step.Spec.Kind != domain.StepGate {
		if !x.current() || x.step.Status != domain.StepSubmitting {
			return domain.ErrConflict
		}
		return nil
	}
	if x.step.Status != domain.StepReady || x.step.Ordinal == 0 || x.attempt.WorkspaceID != x.step.Spec.WorkspaceID {
		return domain.ErrConflict
	}
	steps, err := tx.ReadSteps(ctx, x.run.ID, x.run.PlanRevision)
	if err != nil {
		return err
	}
	for _, step := range steps {
		if step.Ordinal >= x.step.Ordinal {
			break
		}
		if step.Status != domain.StepAccepted {
			return domain.ErrConflict
		}
	}
	return nil
}
