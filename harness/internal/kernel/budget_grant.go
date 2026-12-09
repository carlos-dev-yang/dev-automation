package kernel

import (
	"context"
	"errors"
	"math"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) GrantRunBudget(ctx context.Context, id domain.RunID, actor string, c domain.BudgetGrantCommand) (domain.BudgetGrantRecord, error) {
	if err := c.Validate(); err != nil {
		return domain.BudgetGrantRecord{}, err
	}
	var result domain.BudgetGrantRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		r, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || r.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if r.Request.Replay != nil {
			return domain.ErrUnsupported
		}
		existing, err := tx.FindBudgetGrant(ctx, id, c.CommandID)
		if err == nil {
			if existing.Command != c || existing.Actor != actor {
				return domain.ErrConflict
			}
			result = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if r.Version != c.ExpectedVersion || r.CancelRequested {
			return domain.ErrConflict
		}
		if err := budgetGrantable(ctx, tx, r); err != nil {
			return err
		}
		calls, err := tx.ReadBudget(ctx, id)
		if err != nil {
			return err
		}
		modelTime, err := tx.ReadModelTimeBudget(ctx, id)
		if err != nil {
			return err
		}
		if modelTime.Limit == 0 && c.AdditionalModelTimeMillis > 0 {
			return domain.ErrUnsupported
		}
		if calls.Limit > math.MaxInt64-c.AdditionalCalls || modelTime.Limit > math.MaxInt64-c.AdditionalModelTimeMillis {
			return domain.ErrInvalidRequest
		}
		if err := r.CheckImprovementBudget(calls.Limit + c.AdditionalCalls); err != nil {
			return err
		}
		result = domain.BudgetGrantRecord{RunID: id, Command: c, Actor: actor, PlanRevision: r.PlanRevision, Version: r.Version + 1, CallsBefore: calls, ModelTimeBefore: modelTime, CallsLimit: calls.Limit + c.AdditionalCalls, ModelTimeLimit: modelTime.Limit + c.AdditionalModelTimeMillis, CreatedAt: s.now().UTC().UnixMilli()}
		calls.Limit = result.CallsLimit
		modelTime.Limit = result.ModelTimeLimit
		if err := tx.WriteBudget(ctx, id, calls); err != nil {
			return err
		}
		if err := tx.WriteModelTimeBudget(ctx, id, modelTime); err != nil {
			return err
		}
		if err := tx.InsertBudgetGrant(ctx, result); err != nil {
			return err
		}
		if err := tx.CASRun(ctx, r, r.Version); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "budget.granted", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.BudgetGrantRecord{}, err
	}
	return result, nil
}

func budgetGrantable(ctx context.Context, tx ports.StateTx, r domain.Run) error {
	if r.Status == domain.RunActive || r.Status == domain.RunWaiting {
		return nil
	}
	if r.ParentRunID != "" || (r.Status != domain.RunDone && r.Status != domain.RunFailed) {
		return domain.ErrConflict
	}
	ids, err := tx.BudgetChildren(ctx, r.ID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		child, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if !child.Status.Terminal() && !child.CancelRequested {
			return nil
		}
	}
	return domain.ErrConflict
}
