package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) RecordUnknown(ctx context.Context, id domain.AttemptID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, id)
		if err != nil {
			return err
		}
		if x.attempt.Status != domain.AttemptUnknown {
			if err := domain.CheckAttemptTransition(x.attempt.Status, domain.AttemptUnknown, domain.ExecutionFacts{}); err != nil {
				return err
			}
			previous := x.attempt.Status
			x.attempt.Status = domain.AttemptUnknown
			x.attempt.TokenRevoked = true
			if err := tx.WriteAttempt(ctx, x.attempt, previous); err != nil {
				return err
			}
		}
		return s.blockCollection(ctx, tx, x, "process_unknown")
	})
}
func (s *Service) BlockCollection(ctx context.Context, id domain.AttemptID, reason string) error {
	if reason != "cleanup_required" && reason != "evidence_unavailable" {
		return domain.ErrInvalidRequest
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, id)
		if err != nil {
			return err
		}
		return s.blockCollection(ctx, tx, x, reason)
	})
}
func (s *Service) blockCollection(ctx context.Context, tx ports.StateTx, x executionState, reason string) error {
	if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
		return err
	}
	if x.run.CancelRequested {
		x.run.WaitReason = reason
		return tx.CASRun(ctx, x.run, x.run.Version)
	}
	if !x.current() {
		return nil
	}
	return s.waitExecution(ctx, tx, x, reason)
}
func (s *Service) CancelAllocation(ctx context.Context, id domain.AttemptID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, id)
		if err != nil {
			return err
		}
		if !x.run.CancelRequested || x.attempt.Status != domain.AttemptAllocated {
			return domain.ErrConflict
		}
		effect, err := tx.FindStartEffect(ctx, id)
		if err != nil {
			return err
		}
		if effect.State != "pending" {
			return domain.ErrConflict
		} // Never infer absence after BeginStart.
		if err := domain.CheckAttemptTransition(x.attempt.Status, domain.AttemptCollecting, domain.ExecutionFacts{NotStarted: true}); err != nil {
			return err
		}
		x.attempt.Status = domain.AttemptCollecting
		x.attempt.TokenRevoked = true
		x.attempt.StartOutcome = "not_started"
		if err := tx.WriteAttempt(ctx, x.attempt, domain.AttemptAllocated); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, effect.ID, "pending", "cancelled")
	})
}
