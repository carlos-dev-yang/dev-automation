package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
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
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	if actor == "" || run.Request.Actor != actor {
		return result, domain.ErrUnauthorized
	}
	result.Run = run
	result.SkillReview, err = s.pendingSkillReview(ctx, run)
	if err != nil {
		return RunInspection{}, err
	}
	result.GateFailure, err = s.pendingGateFailure(ctx, run)
	if err != nil {
		return RunInspection{}, err
	}
	result.RecoveryBlock, err = s.pendingRecoveryBlock(ctx, run, result.GateFailure)
	if err != nil {
		return RunInspection{}, err
	}
	result.ActivationBlock, err = s.pendingActivationBlock(ctx, run)
	if err != nil {
		return RunInspection{}, err
	}
	decision, err := s.store.PendingDecision(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if err == nil {
		result.Decision = &decision
	}
	final, err := s.store.ReadFinalization(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if err == nil {
		result.Finalization = &final
	}
	return result, nil
}
