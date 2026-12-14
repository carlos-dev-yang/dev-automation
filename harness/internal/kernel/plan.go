package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) SetPlan(ctx context.Context, id domain.RunID, actor string, expected int64, plan domain.Plan) (domain.Run, error) {
	if plan.Phase == "execution" {
		return domain.Run{}, domain.ErrUnsupported
	} // Gate 0 activation must preserve accumulated budgets.
	if err := plan.Validate(); err != nil {
		return domain.Run{}, err
	}
	if s.inputs == nil {
		return domain.Run{}, domain.ErrUnsupported
	}
	snapshot, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return domain.Run{}, err
	}
	if snapshot.Request.Actor != actor {
		return domain.Run{}, domain.ErrUnauthorized
	}
	if snapshot.Version != expected || snapshot.Status != domain.RunPlanning || snapshot.CancelRequested {
		return domain.Run{}, domain.ErrConflict
	}
	if err := snapshot.CheckReplayPlan(plan); err != nil {
		return domain.Run{}, err
	}
	if err := snapshot.CheckImprovementBudget(plan.BudgetCalls); err != nil {
		return domain.Run{}, err
	}
	if err := s.inputs.ValidatePlan(ctx, snapshot, plan); err != nil {
		return domain.Run{}, err
	}
	steps, err := prepareInitialSteps(plan)
	if err != nil {
		return domain.Run{}, err
	}
	var result domain.Run
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		r, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if r.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if r.Version != expected || r.CancelRequested || r.Status != domain.RunPlanning {
			return domain.ErrConflict
		}
		if err := domain.CheckRunTransition(r.Status, domain.RunActive, domain.TransitionFacts{PlanReady: true}); err != nil {
			return err
		}
		if err := validatePlanSource(ctx, tx, r, plan); err != nil {
			return err
		}
		if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: id, Revision: r.PlanRevision, Plan: plan}); err != nil {
			return err
		}
		if err := tx.InsertBudget(ctx, id, domain.Budget{Limit: plan.BudgetCalls, GateReserve: plan.GateReserve}); err != nil {
			return err
		}
		if err := tx.WriteModelTimeBudget(ctx, id, domain.Budget{Limit: plan.ModelTimeBudgetMillis, GateReserve: plan.ModelTimeGateReserveMillis}); err != nil {
			return err
		}
		for i, prepared := range steps {
			prepared.RunID = id
			prepared.PlanRevision = r.PlanRevision
			if i == 0 {
				prepared.Status = domain.StepReady
			}
			if err := tx.InsertStep(ctx, prepared); err != nil {
				return err
			}
		}
		r.Status = domain.RunActive
		if err := tx.CASRun(ctx, r, expected); err != nil {
			return err
		}
		r.Version++
		if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "plan.activated", EntityID: string(id), Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		result = r
		return nil
	})
	return result, err
}
func (s *Service) Cancel(ctx context.Context, id domain.RunID, actor string) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error { return s.cancelRun(ctx, tx, id, actor) })
}
func (s *Service) cancelRun(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string) error {
	return s.stopWithIntent(ctx, tx, id, actor, 0, "archive")
}
func (s *Service) stopWithIntent(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, version int64, intent string) error {
	r, err := tx.ReadRun(ctx, id)
	if err != nil {
		return err
	}
	if version != 0 && (r.Version != version || r.Status.Terminal() || r.CancelRequested) {
		return domain.ErrConflict
	}
	if r.Request.Actor != actor {
		return domain.ErrUnauthorized
	}
	children, err := tx.BudgetChildren(ctx, id)
	if err != nil {
		return err
	}
	if len(children) > 1000 {
		return domain.ErrConflict
	}
	if err := s.cancelInTransaction(ctx, tx, r, intent); err != nil {
		return err
	}
	cancelledChild := false
	for _, childID := range children {
		child, err := tx.ReadRun(ctx, childID)
		if err != nil {
			return err
		}
		if child.Request.Actor != actor || child.ParentRunID != id {
			return domain.ErrConflict
		}
		cancelledChild = cancelledChild || (!child.Status.Terminal() && !child.CancelRequested)
		if err := s.cancelInTransaction(ctx, tx, child, "archive"); err != nil {
			return err
		}
	}
	if r.Status.Terminal() && cancelledChild {
		if err := tx.CASRun(ctx, r, r.Version); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: r.ID, Kind: "budget.children_cancelled", EntityID: string(r.ID), Payload: actor, CreatedAt: s.now().UTC().UnixMilli()})
	}
	return nil
}

func (s *Service) cancelInTransaction(ctx context.Context, tx ports.StateTx, r domain.Run, intent string) error {
	if r.CancelRequested || r.Status.Terminal() {
		return nil
	}
	if err := domain.CheckRunTransition(r.Status, domain.RunStopping, domain.TransitionFacts{}); err != nil {
		return err
	}
	if err := s.checkpointEvent(ctx, tx, r.ID, "intent", domain.Checkpoint{Intent: intent, Version: r.Version}); err != nil {
		return err
	}
	r.Status, r.CancelRequested = domain.RunStopping, true
	if err := tx.CASRun(ctx, r, r.Version); err != nil {
		return err
	}
	if remoteGoal(r.Request.Goal) {
		if err := cancelPendingRemote(ctx, tx, r.ID, s.now().UnixMilli()); err != nil {
			return err
		}
	}
	if err := cancelPendingSync(ctx, tx, r.ID, s.now().UTC().UnixMilli()); err != nil {
		return err
	}
	if err := tx.RevokeRunTokens(ctx, r.ID); err != nil {
		return err
	}
	id, err := newID()
	if err != nil {
		return err
	}
	if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID(id), RunID: r.ID, Kind: "stop_run", Key: "stop_run:" + string(r.ID), State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: r.ID, Kind: "run.cancel_requested", EntityID: string(r.ID), Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()})
}

func prepareInitialSteps(plan domain.Plan) ([]domain.Step, error) {
	steps := make([]domain.Step, len(plan.Steps))
	for i, spec := range plan.Steps {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		steps[i] = domain.Step{ID: domain.StepID(id), Version: 1, Ordinal: i, Spec: spec, Status: domain.StepPending, NextPurpose: "work"}
	}
	return steps, nil
}
