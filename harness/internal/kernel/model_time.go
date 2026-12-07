package kernel

import (
	"context"
	"errors"
	"math"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func reserveModelTime(ctx context.Context, tx ports.StateTx, id domain.RunID, gate bool, inputs ...domain.ReadyInput) (bool, error) {
	b, err := tx.ReadModelTimeBudget(ctx, id)
	if err != nil {
		return false, err
	}
	if b.Limit == 0 {
		return false, nil
	} // Legacy plans retain their call/deadline bounds.
	var amount int64
	for _, input := range inputs {
		if input.TimeoutMillis <= 0 || amount > math.MaxInt64-input.TimeoutMillis {
			return false, domain.ErrInvalidRequest
		}
		amount += input.TimeoutMillis
	}
	if err := b.Reserve(amount, gate); err != nil {
		return false, err
	}
	return true, tx.WriteModelTimeBudget(ctx, id, b)
}
func settleModelTime(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	if a.ModelTimeReservationMillis == 0 {
		return nil
	}
	b, err := tx.ReadModelTimeBudget(ctx, a.RunID)
	if err != nil {
		return err
	}
	actual := a.Usage.ElapsedMillis
	if a.StartOutcome == "not_started" {
		actual = domain.KnownInt64{Known: true}
	}
	if err := b.Settle(a.ModelTimeReservationMillis, actual); err != nil {
		return err
	}
	return tx.WriteModelTimeBudget(ctx, a.RunID, b)
}

type RunBudget struct {
	Wait            *domain.BudgetWait         `json:"wait,omitempty"`
	Grants          []domain.BudgetGrantRecord `json:"grants"`
	Calls           domain.Budget              `json:"calls"`
	ModelTimeMillis domain.Budget              `json:"model_time_millis"`
	ModelTimeMode   string                     `json:"model_time_mode"`
}

func (s *Service) ReadRunBudget(ctx context.Context, id domain.RunID, actor string) (RunBudget, error) {
	var result RunBudget
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		result.Calls, err = tx.ReadBudget(ctx, id)
		if err != nil {
			return err
		}
		result.ModelTimeMillis, err = tx.ReadModelTimeBudget(ctx, id)
		if err != nil {
			return err
		}
		if run.Status == domain.RunWaiting && run.WaitReason == "budget" {
			wait, err := tx.ReadBudgetWait(ctx, id)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if err == nil {
				result.Wait = &wait
			}
		}
		result.Grants, err = tx.BudgetGrants(ctx, id)
		return err
	})
	result.ModelTimeMode = "reserved_elapsed"
	if result.ModelTimeMillis.Limit == 0 {
		result.ModelTimeMode = "legacy_call_deadline_bound"
	}
	return result, err
}
