package kernel

import (
	"context"
	"errors"
	"math"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func reserveModelTime(ctx context.Context, tx ports.StateTx, id domain.RunID, gate bool, inputs ...domain.ReadyInput) (bool, error) {
	var amount int64
	for _, input := range inputs {
		if input.TimeoutMillis <= 0 || amount > math.MaxInt64-input.TimeoutMillis {
			return false, domain.ErrInvalidRequest
		}
		amount += input.TimeoutMillis
	}
	accounts, err := fundingAccounts(ctx, tx, id, gate, true)
	if err != nil {
		return false, err
	}
	timed := false
	for _, account := range accounts {
		b, err := tx.ReadModelTimeBudget(ctx, account.id)
		if err != nil {
			return false, err
		}
		if b.Limit == 0 {
			continue
		} // Existing legacy roots retain call/deadline bounds.
		if err := b.Reserve(amount, account.gate); err != nil {
			return false, err
		}
		if err := tx.WriteModelTimeBudget(ctx, account.id, b); err != nil {
			return false, err
		}
		timed = true
	}
	return timed, nil
}
func settleModelTime(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	if a.ModelTimeReservationMillis == 0 {
		return nil
	}
	actual := a.Usage.ElapsedMillis
	if a.StartOutcome == "not_started" {
		actual = domain.KnownInt64{Known: true}
	}
	accounts, err := fundingAccounts(ctx, tx, a.RunID, false, false)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		b, err := tx.ReadModelTimeBudget(ctx, account.id)
		if err != nil {
			return err
		}
		if b.Limit == 0 {
			continue
		}
		if err := b.Settle(a.ModelTimeReservationMillis, actual); err != nil {
			return err
		}
		if err := tx.WriteModelTimeBudget(ctx, account.id, b); err != nil {
			return err
		}
	}
	return nil
}

type RunBudget struct {
	HostCalls       *domain.Budget             `json:"host_calls,omitempty"`
	Parent          *ParentBudget              `json:"parent,omitempty"`
	Wait            *domain.BudgetWait         `json:"wait,omitempty"`
	Grants          []domain.BudgetGrantRecord `json:"grants"`
	Calls           domain.Budget              `json:"calls"`
	ModelTimeMillis domain.Budget              `json:"model_time_millis"`
	ModelTimeMode   string                     `json:"model_time_mode"`
}

// ParentBudget already includes this child's charges. Do not add both totals.
type ParentBudget struct {
	RunID           domain.RunID  `json:"run_id"`
	Calls           domain.Budget `json:"calls"`
	ModelTimeMillis domain.Budget `json:"model_time_millis"`
	ModelTimeMode   string        `json:"model_time_mode"`
}

func readParentBudget(ctx context.Context, tx ports.StateTx, run domain.Run) (*ParentBudget, error) {
	if run.ParentRunID == "" {
		return nil, nil
	}
	id := run.ParentRunID
	parent, err := tx.ReadRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if parent.Request.Actor != run.Request.Actor {
		return nil, domain.ErrUnauthorized
	}
	calls, err := tx.ReadBudget(ctx, id)
	if err != nil {
		return nil, err
	}
	timed, err := tx.ReadModelTimeBudget(ctx, id)
	if err != nil {
		return nil, err
	}
	mode := "reserved_elapsed"
	if timed.Limit == 0 {
		mode = "legacy_call_deadline_bound"
	}
	return &ParentBudget{RunID: id, Calls: calls, ModelTimeMillis: timed, ModelTimeMode: mode}, nil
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
		if b := run.Request.Chat; b != nil {
			turn, e := tx.ReadChat(ctx, b.ID)
			if e != nil {
				return e
			}
			h, e := s.history(ctx, tx, turn)
			if e != nil {
				return e
			}
			result.HostCalls = domain.LedgerOf(h.Calls).HostCalls
		}
		result.Parent, err = readParentBudget(ctx, tx, run)
		if err != nil {
			return err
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
