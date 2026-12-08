package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) pendingRecoveryBlock(ctx context.Context, run domain.Run, failure *domain.GateFailure) (*domain.PreparationBlock, error) {
	if failure == nil || run.Status != domain.RunWaiting || run.WaitReason != "decision" {
		return nil, nil
	}
	var result *domain.PreparationBlock
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadRun(ctx, run.ID)
		if err != nil {
			return err
		}
		if current.Version != run.Version {
			return domain.ErrConflict
		}
		block, err := tx.ReadPreparationBlock(ctx, run.ID, "recovery", failure.BatchID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		result = &block
		return nil
	})
	return result, err
}

// RetryDevelopmentRecovery only requeues preparation. The current failure,
// original Blueprint limits, evidence and HEAD are rechecked before activation.
func (s *Service) RetryDevelopmentRecovery(ctx context.Context, id domain.RunID, actor string, version int64) error {
	inspected, err := s.InspectRun(ctx, id, actor)
	if err != nil {
		return err
	}
	if version <= 0 || inspected.Run.Version != version || inspected.RecoveryBlock == nil || inspected.GateFailure == nil {
		return domain.ErrConflict
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Version != version || run.CancelRequested || run.Status != domain.RunWaiting || run.WaitReason != "decision" {
			return domain.ErrConflict
		}
		if err := retryRecoveryBoundary(ctx, tx, run, *inspected.GateFailure); err != nil {
			return err
		}
		run.WaitReason = "recovery"
		if err := tx.CASRun(ctx, run, version); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(struct {
			Actor           string `json:"actor"`
			ExpectedVersion int64  `json:"expected_version"`
			BatchID         string `json:"batch_id"`
		}{actor, version, inspected.GateFailure.BatchID})
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "development.recovery_retried", EntityID: inspected.GateFailure.BatchID, Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
	})
}

func retryRecoveryBoundary(ctx context.Context, tx ports.StateTx, run domain.Run, failure domain.GateFailure) error {
	plan, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return err
	}
	if plan.Plan.Workflow != "dev-feature" || plan.Plan.Phase != "execution" || failure.Candidate.Target.Kind != domain.TargetCommit {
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
	if _, err := tx.ReadPreparationBlock(ctx, run.ID, "recovery", failure.BatchID); err != nil {
		return err
	}
	producer, err := tx.ReadAttempt(ctx, failure.Candidate.AttemptID)
	if err != nil {
		return err
	}
	if err := checkLease(ctx, tx, producer); err != nil {
		return err
	}
	_, err = developmentQuiescent(ctx, tx, run.ID)
	return err
}
