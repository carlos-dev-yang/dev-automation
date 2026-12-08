package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithDevelopmentRecovery(planner ports.DevelopmentRecoveryPlanner, inspector ports.TargetInspector) Option {
	return func(s *Service) { s.recovery = planner; s.recoveryInspector = inspector }
}

// ActivateRecovery is an internal coordinator action within the already approved
// Blueprint. The stored child plan is its replay receipt; no second queue or
// resettable budget is created. Caller-supplied failure summaries are rechecked.
func (s *Service) ActivateRecovery(ctx context.Context, id domain.RunID, version int64, source domain.DevelopmentRecoverySource) (domain.PlanRecord, error) {
	var result domain.PlanRecord
	if s.recovery == nil || s.recoveryInspector == nil || s.inputs == nil {
		return result, domain.ErrUnsupported
	}
	var snapshot recoveryState
	replay := false
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = recoveryReplay(ctx, tx, id, source)
		if err == nil {
			replay = true
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		snapshot, err = readRecoveryState(ctx, tx, id, version, source)
		return err
	})
	if err != nil || replay {
		return result, err
	}
	if err := s.verifyRecoveryEvidence(ctx, snapshot); err != nil {
		return result, err
	}
	plan, err := s.recovery.CompileRecovery(ctx, snapshot.Run, snapshot.Parent, source)
	if err != nil {
		return result, err
	}
	if err := s.validateRecoveryProposal(ctx, snapshot, source, plan); err != nil {
		return result, err
	}
	steps, err := developmentSteps(plan)
	if err != nil {
		return result, err
	}
	scope := domain.InputScope{Run: snapshot.Run, Plan: plan, Step: steps[0]}
	limit, err := s.recoveryWorkLimit(ctx, scope)
	if err != nil {
		return result, err
	}
	observed, err := s.recoveryInspector.ObserveTarget(ctx, snapshot.Resource, snapshot.Run.Request.RepoID)
	if err != nil {
		return result, err
	}
	if observed.Dirty || !observed.Target.Equal(source.Failure.Candidate.Target) {
		return result, domain.ErrConflict
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		existing, err := recoveryReplay(ctx, tx, id, source)
		if err == nil {
			result = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		current, err := readRecoveryState(ctx, tx, id, version, source)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(snapshot, current) {
			return domain.ErrConflict
		}
		if err := checkRecoveryCapacity(ctx, tx, current.Run, current.Parent, limit); err != nil {
			return err
		}
		result, err = s.activateRecoveryTx(ctx, tx, current, plan, steps)
		return err
	})
	if err != nil {
		return domain.PlanRecord{}, err
	}
	return result, nil
}

func recoveryReplay(ctx context.Context, tx ports.StateTx, id domain.RunID, source domain.DevelopmentRecoverySource) (domain.PlanRecord, error) {
	var empty domain.PlanRecord
	if source.ParentRevision <= 0 || source.Failure.RunID != id {
		return empty, domain.ErrInvalidRequest
	}
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return empty, err
	}
	child, err := tx.ReadPlan(ctx, id, source.ParentRevision+1)
	if err != nil {
		return empty, err
	}
	if run.PlanRevision < child.Revision || !reflect.DeepEqual(child.Plan.Recovery, &source) {
		return empty, domain.ErrConflict
	}
	return child, nil
}

func (s *Service) validateRecoveryProposal(ctx context.Context, x recoveryState, source domain.DevelopmentRecoverySource, plan domain.Plan) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	if plan.Phase != "execution" || plan.Workflow != x.Parent.Workflow || plan.Version != x.Parent.Version || !reflect.DeepEqual(plan.Recovery, &source) || !reflect.DeepEqual(plan.Development, x.Parent.Development) || !reflect.DeepEqual(plan.BlueprintBoundary, x.Parent.BlueprintBoundary) || !plan.Source.Equal(x.Parent.Source) || plan.BudgetCalls != x.Parent.BudgetCalls || plan.GateReserve != x.Parent.GateReserve || plan.ModelTimeBudgetMillis != x.Parent.ModelTimeBudgetMillis || plan.ModelTimeGateReserveMillis != x.Parent.ModelTimeGateReserveMillis {
		return domain.ErrConflict
	}
	next := x.Run
	next.PlanRevision++
	if err := s.inputs.ValidatePlan(ctx, next, plan); err != nil {
		return err
	}
	for _, step := range plan.Steps {
		if step.WorkspaceID != x.Workspace.ID {
			return domain.ErrConflict
		}
	}
	return s.verifyEvidence(ctx, plan.Snapshot)
}

func (s *Service) activateRecoveryTx(ctx context.Context, tx ports.StateTx, x recoveryState, plan domain.Plan, steps []domain.Step) (domain.PlanRecord, error) {
	var result domain.PlanRecord
	calls, err := tx.ReadBudget(ctx, x.Run.ID)
	if err != nil {
		return result, err
	}
	if err := developmentCapacity(calls, plan); err != nil {
		return result, err
	}
	facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
	if err := domain.CheckRunTransition(x.Run.Status, domain.RunActive, facts); err != nil {
		return result, err
	}
	next := x.Run
	next.Status = domain.RunActive
	next.WaitReason = ""
	next.PlanRevision++
	result = domain.PlanRecord{RunID: next.ID, Revision: next.PlanRevision, Plan: plan}
	if err := tx.InsertPlan(ctx, result); err != nil {
		return result, err
	}
	if err := tx.PutArtifact(ctx, plan.Snapshot); err != nil {
		return result, err
	}
	for _, step := range steps {
		step.RunID = next.ID
		step.PlanRevision = next.PlanRevision
		if err := tx.InsertStep(ctx, step); err != nil {
			return result, err
		}
	}
	if err := tx.CASRun(ctx, next, x.Run.Version); err != nil {
		return result, err
	}
	raw, err := domain.EncodeStrict(plan.Recovery)
	if err != nil {
		return result, err
	}
	err = tx.AppendEvent(ctx, domain.Event{RunID: next.ID, Kind: "development.recovery_activated", EntityID: plan.Recovery.Failure.BatchID, Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
	return result, err
}
