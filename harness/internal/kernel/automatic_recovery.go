package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// QueueDevelopmentRecovery marks durable preparation, not a model allocation.
// A human decision wait cannot be automatically converted back to this state.
func (s *Service) QueueDevelopmentRecovery(ctx context.Context, id domain.StepID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		step, err := tx.ReadStep(ctx, id)
		if err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, step.RunID, step.PlanRevision)
		if err != nil {
			return err
		}
		if plan.Plan.Workflow != "dev-feature" || plan.Plan.Phase != "execution" {
			return domain.ErrUnsupported
		}
		candidate, err := tx.ReadCandidate(ctx, id)
		if err != nil {
			return err
		}
		if candidate.Target.Kind != domain.TargetCommit {
			return domain.ErrUnsupported
		}
		return s.waitForRecoveryBoundary(ctx, tx, step, "recovery")
	})
}

// AdvanceDevelopmentRecovery consumes only queued preparation. Failure latches
// into human decision wait, so polling/restarts cannot repeat compilation forever.
func (s *Service) AdvanceDevelopmentRecovery(ctx context.Context, id domain.RunID) error {
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return err
	}
	if run.CancelRequested || run.Status != domain.RunWaiting || run.WaitReason != "recovery" {
		return nil
	}
	failure, err := s.pendingGateFailure(ctx, run)
	if err != nil {
		return err
	}
	if failure == nil {
		return domain.ErrConflict
	}
	err = s.prepareAutomaticRecovery(ctx, run, *failure)
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return s.blockAutomaticRecovery(ctx, run, *failure, recoveryBlockCode(err))
}

func (s *Service) prepareAutomaticRecovery(ctx context.Context, run domain.Run, failure domain.GateFailure) error {
	planner, ok := s.recovery.(ports.AutomaticRecoveryPlanner)
	if !ok {
		return domain.ErrUnsupported
	}
	var parent domain.PlanRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		parent, err = tx.ReadPlan(ctx, run.ID, run.PlanRevision)
		return err
	})
	if err != nil {
		return err
	}
	source, err := planner.RecoverySource(ctx, run, parent.Plan, failure)
	if err != nil {
		return err
	}
	_, err = s.ActivateRecovery(ctx, run.ID, run.Version, source)
	return err
}

func recoveryBlockCode(err error) string {
	for _, known := range []error{domain.ErrRecoveryExhausted, domain.ErrBudgetExhausted, domain.ErrEvidenceUnavailable, domain.ErrUnsupported, domain.ErrInvalidRequest} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	if errors.Is(err, domain.ErrConflict) {
		return "source_or_state_changed"
	}
	return "recovery_preparation_failed"
}

func (s *Service) blockAutomaticRecovery(ctx context.Context, expected domain.Run, failure domain.GateFailure, code string) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, expected.ID)
		if err != nil {
			return err
		}
		if run.Version != expected.Version || run.CancelRequested || run.Status != domain.RunWaiting || run.WaitReason != "recovery" {
			return domain.ErrConflict
		}
		step, err := tx.ReadStep(ctx, failure.StepID)
		if err != nil {
			return err
		}
		current, err := readGateFailure(ctx, tx, run, step)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, failure) {
			return domain.ErrConflict
		}
		run.WaitReason = "decision"
		if err := tx.CASRun(ctx, run, expected.Version); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(struct {
			BatchID string `json:"batch_id"`
			Code    string `json:"code"`
		}{failure.BatchID, code})
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "development.recovery_blocked", EntityID: failure.BatchID, Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
	})
}
