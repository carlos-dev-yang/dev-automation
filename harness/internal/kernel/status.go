package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type RunInspection struct {
	SkillReview     *domain.EvolutionFinding
	ActivationBlock *domain.PreparationBlock
	RecoveryBlock   *domain.PreparationBlock
	GateFailure     *domain.GateFailure
	Run             domain.Run
	Decision        *domain.Decision
	Finalization    *domain.Finalization
}

// InspectRun returns user-visible state only after verifying its immutable owner.
// Write commands still recheck versions; this is a read, not an execution grant.
func (s *Service) InspectRun(ctx context.Context, id domain.RunID, actor string) (RunInspection, error) {
	var result RunInspection
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = inspectRun(ctx, tx, id, actor)
		return err
	})
	return result, err
}

func inspectRun(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string) (RunInspection, error) {
	var result RunInspection
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	if actor == "" || run.Request.Actor != actor {
		return result, domain.ErrUnauthorized
	}
	result.Run = run
	result.SkillReview, err = pendingSkillReview(ctx, tx, run)
	if err != nil {
		return RunInspection{}, err
	}
	result.GateFailure, err = readPendingGateFailure(ctx, tx, run)
	if err != nil {
		return RunInspection{}, err
	}
	result.RecoveryBlock, err = pendingRecoveryBlock(ctx, tx, run, result.GateFailure)
	if err != nil {
		return RunInspection{}, err
	}
	result.ActivationBlock, err = pendingActivationBlock(ctx, tx, run)
	if err != nil {
		return RunInspection{}, err
	}
	decision, err := tx.PendingDecision(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if err == nil {
		result.Decision = &decision
	}
	final, err := tx.ReadFinalization(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if err == nil {
		result.Finalization = &final
	}
	return result, nil
}
