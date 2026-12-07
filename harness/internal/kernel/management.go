package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func managementKey(kind string, id domain.AttemptID) string {
	if kind == "stop_attempt" {
		return "stop:" + string(id)
	}
	return "collect:" + string(id)
}
func (s *Service) BeginManagement(ctx context.Context, id domain.AttemptID, kind string) (domain.Effect, error) {
	if kind != "stop_attempt" && kind != "collect_attempt" {
		return domain.Effect{}, domain.ErrInvalidRequest
	}
	var effect domain.Effect
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		a, err := tx.ReadAttempt(ctx, id)
		if err != nil {
			return err
		}
		if kind == "collect_attempt" && a.Status != domain.AttemptCollecting {
			return domain.ErrConflict
		}
		if kind == "stop_attempt" && a.Status != domain.AttemptRunning && a.Status != domain.AttemptUnknown && a.Status != domain.AttemptStopping {
			return domain.ErrConflict
		}
		key := managementKey(kind, id)
		effect, err = tx.ReadEffectByKey(ctx, key)
		if errors.Is(err, domain.ErrNotFound) {
			effect = domain.Effect{ID: domain.EffectID("management:" + key), RunID: a.RunID, AttemptID: id, Kind: kind, Key: key, State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}
			if err := tx.InsertEffect(ctx, effect); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		now := s.now().UTC().UnixMilli()
		if effect.State != "pending" && effect.State != "failed" {
			return domain.ErrConflict
		}
		if effect.ExecutionTries >= 2 || (effect.ManagementDeadline > 0 && now >= effect.ManagementDeadline) {
			return domain.ErrBudgetExhausted
		}
		if effect.NextEligibleAt > now {
			return domain.ErrConflict
		}
		previous := effect.State
		if effect.ManagementDeadline == 0 {
			effect.ManagementDeadline = now + 30000
		}
		effect.ExecutionTries++
		effect.State = "executing"
		return tx.WriteManagedEffect(ctx, effect, previous)
	})
	if err != nil {
		return domain.Effect{}, err
	}
	return effect, nil
}
func (s *Service) EndManagement(ctx context.Context, id domain.EffectID, succeeded bool) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		effect, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if effect.Kind != "stop_attempt" && effect.Kind != "collect_attempt" {
			return domain.ErrInvalidRequest
		}
		if effect.State != "executing" {
			return domain.ErrConflict
		}
		effect.State = "failed"
		effect.NextEligibleAt = s.now().UTC().UnixMilli() + 1000
		if succeeded {
			effect.State = "succeeded"
			effect.NextEligibleAt = 0
		}
		return tx.WriteManagedEffect(ctx, effect, "executing")
	})
}

// RecoverManagement is called only during singleton daemon recovery. Stop is preceded by Observe;
// Collect is idempotent for the same owned identity. Recovery retains the spent attempt count.
func (s *Service) RecoverManagement(ctx context.Context, a domain.Attempt) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		for _, kind := range []string{"stop_attempt", "collect_attempt"} {
			effect, err := tx.ReadEffectByKey(ctx, managementKey(kind, a.ID))
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if effect.State != "executing" {
				continue
			}
			effect.State = "failed"
			effect.NextEligibleAt = s.now().UTC().UnixMilli()
			if kind == "collect_attempt" && a.Status == domain.AttemptExited && a.CleanupComplete {
				effect.State = "succeeded"
			}
			if err := tx.WriteManagedEffect(ctx, effect, "executing"); err != nil {
				return err
			}
		}
		return nil
	})
}
