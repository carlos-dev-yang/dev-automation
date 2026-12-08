package kernel

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// The approved body is immutable evidence, not a fresh planner decision. Read
// outside SQLite; Claim rechecks the entire authority before counting/allocating.
func (s *Service) recoveryWorkLimit(ctx context.Context, scope domain.InputScope) (int, error) {
	repair, err := isRecoveryWork(scope.Step, scope.Plan)
	if err != nil || !repair {
		return -1, err
	}
	plan := scope.Plan
	if err := plan.Validate(); err != nil {
		return 0, err
	}
	body := plan.Development.Blueprint.Body
	if body.Size > 1<<20 {
		return 0, domain.ErrInvalidRequest
	}
	if err := s.verifyEvidence(ctx, body); err != nil {
		return 0, err
	}
	raw, err := s.evidence.Read(ctx, body)
	if err != nil {
		return 0, err
	}
	var blueprint domain.Blueprint
	if err := domain.DecodeStrict(raw, &blueprint); err != nil {
		return 0, err
	}
	boundary := plan.BlueprintBoundary
	if blueprint.SchemaVersion != "blueprint-v1" || blueprint.RunID != scope.Run.ID || blueprint.PlanRevision != boundary.PlanRevision || blueprint.RecoveryAttempts < 0 || blueprint.RecoveryAttempts > boundary.MaxRecoveryAttempts {
		return 0, domain.ErrConflict
	}
	return blueprint.RecoveryAttempts, nil
}

func isRecoveryWork(step domain.Step, plan domain.Plan) (bool, error) {
	if plan.Recovery == nil {
		return false, nil
	}
	if step.Ordinal < 0 || step.Ordinal >= len(plan.Steps) || !reflect.DeepEqual(step.Spec, plan.Steps[step.Ordinal]) {
		return false, domain.ErrConflict
	}
	if step.Ordinal != 0 {
		return false, nil
	}
	if step.Spec.Name != "recovery:"+plan.Recovery.OriginStep || step.Spec.Kind != domain.StepWork || !step.Spec.Mutable {
		return false, domain.ErrConflict
	}
	return true, nil
}

// Count issued work, including continuation/finalization and unknown or
// not-started outcomes. Call-budget refunds do not replenish the recovery cap.
// Evaluators and ordinary future Slice workers are not repair work.
func checkRecoveryCapacity(ctx context.Context, tx ports.StateTx, run domain.Run, plan domain.Plan, limit int) error {
	if limit < 0 {
		return nil
	}
	if limit == 0 {
		return domain.ErrRecoveryExhausted
	}
	attempts, err := tx.Attempts(ctx, run.ID)
	if err != nil {
		return err
	}
	plans := map[int64]domain.Plan{run.PlanRevision: plan}
	count := 0
	for _, attempt := range attempts {
		if attempt.BatchID != "" {
			continue
		}
		old, ok := plans[attempt.PlanRevision]
		if !ok {
			record, err := tx.ReadPlan(ctx, run.ID, attempt.PlanRevision)
			if err != nil {
				return err
			}
			old = record.Plan
			plans[attempt.PlanRevision] = old
		}
		if old.Recovery == nil {
			continue
		}
		step, err := tx.ReadStep(ctx, attempt.StepID)
		if err != nil {
			return err
		}
		if step.RunID != run.ID || step.PlanRevision != attempt.PlanRevision {
			return domain.ErrConflict
		}
		repair, err := isRecoveryWork(step, old)
		if err != nil {
			return err
		}
		if !repair {
			continue
		}
		if !reflect.DeepEqual(old.Development, plan.Development) || !reflect.DeepEqual(old.BlueprintBoundary, plan.BlueprintBoundary) {
			return domain.ErrConflict
		}
		count++
		if count >= limit {
			return domain.ErrRecoveryExhausted
		}
	}
	return nil
}
