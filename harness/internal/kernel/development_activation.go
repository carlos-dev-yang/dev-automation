package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithDevelopmentPlanner(p ports.DevelopmentPlanner) Option {
	return func(s *Service) { s.development = p }
}

// ActivateDevelopment records approval and activates one budget-preserving revision.
// An empty actor is the internal within_scope policy path, never a transport identity.
// The public owner path supplies an authenticated actor and the exact reviewed target.
func (s *Service) ActivateDevelopment(ctx context.Context, id domain.RunID, actor string, c domain.DevelopmentCommand) (domain.DevelopmentActivation, error) {
	var result domain.DevelopmentActivation
	if err := c.Validate(); err != nil {
		return result, err
	}
	if s.development == nil || s.inputs == nil {
		return result, domain.ErrUnsupported
	}
	var snapshot developmentState
	replay := false
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		found, err := developmentReplay(ctx, tx, id, actor, c)
		if err == nil {
			result = found
			replay = true
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		snapshot, err = readDevelopmentState(ctx, tx, id)
		if err != nil {
			return err
		}
		return developmentCommandMatches(snapshot, actor, c)
	})
	if err != nil || replay {
		return result, err
	}
	mode, err := s.development.DevelopmentApprovalMode(ctx, snapshot.Run, snapshot.Parent)
	if err != nil {
		return result, err
	}
	if (mode != "owner" && mode != "within_scope") || (mode == "owner" && actor == "") || (mode == "within_scope" && len(snapshot.Gate.Roles) == 0) {
		return result, domain.ErrUnauthorized
	}
	if err := s.verifyDevelopmentEvidence(ctx, snapshot); err != nil {
		return result, err
	}
	plan, err := s.development.CompileDevelopment(ctx, snapshot.Run, snapshot.Parent, snapshot.Source)
	if err != nil {
		return result, err
	}
	if err := s.validateDevelopmentProposal(ctx, snapshot, plan); err != nil {
		return result, err
	}
	steps, err := developmentSteps(plan)
	if err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		existing, err := developmentReplay(ctx, tx, id, actor, c)
		if err == nil {
			result = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		current, err := readDevelopmentState(ctx, tx, id)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, snapshot) {
			return domain.ErrConflict
		}
		result, err = s.activateDevelopmentTx(ctx, tx, current, actor, c, mode, plan, steps)
		return err
	})
	if err != nil {
		return domain.DevelopmentActivation{}, err
	}
	return result, nil
}
func developmentReplay(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.DevelopmentCommand) (domain.DevelopmentActivation, error) {
	var empty domain.DevelopmentActivation
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return empty, err
	}
	if actor != "" && actor != run.Request.Actor {
		return empty, domain.ErrUnauthorized
	}
	existing, err := tx.FindDevelopmentActivation(ctx, id, c.CommandID)
	if err != nil {
		return empty, err
	}
	if existing.Actor != actor || !reflect.DeepEqual(existing.Command, c) {
		return empty, domain.ErrConflict
	}
	return existing, nil
}
func developmentCommandMatches(x developmentState, actor string, c domain.DevelopmentCommand) error {
	if actor != "" && actor != x.Run.Request.Actor {
		return domain.ErrUnauthorized
	}
	if x.Run.Version != c.ExpectedVersion || x.Gate.ID != c.GateBatchID || x.Gate.Version != c.GateBatchVersion || !x.Gate.Target.Equal(c.Target) {
		return domain.ErrConflict
	}
	return nil
}
func (s *Service) validateDevelopmentProposal(ctx context.Context, x developmentState, plan domain.Plan) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	if plan.Phase != "execution" || plan.Recovery != nil || !reflect.DeepEqual(plan.Development, &x.Source) || plan.BudgetCalls != x.Parent.BudgetCalls || plan.GateReserve != x.Parent.GateReserve || plan.ModelTimeBudgetMillis != x.Parent.ModelTimeBudgetMillis || plan.ModelTimeGateReserveMillis != x.Parent.ModelTimeGateReserveMillis {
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
func developmentSteps(plan domain.Plan) ([]domain.Step, error) {
	steps := make([]domain.Step, len(plan.Steps))
	for i, spec := range plan.Steps {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		steps[i] = domain.Step{ID: domain.StepID(id), Version: 1, Ordinal: i, Spec: spec, Status: domain.StepPending, NextPurpose: "work"}
	}
	steps[0].Status = domain.StepReady
	return steps, nil
}
func developmentCapacity(calls domain.Budget, plan domain.Plan) error {
	var work, evaluate int64
	for _, step := range plan.Steps {
		if step.Kind != domain.StepGate {
			work++
		}
		evaluate += int64(len(step.RequiredRoles))
	}
	if work == 0 || evaluate < 2 {
		return domain.ErrConflict
	}
	if err := calls.Reserve(work, false); err != nil {
		return err
	}
	return calls.Reserve(evaluate, true)
}
func (s *Service) activateDevelopmentTx(ctx context.Context, tx ports.StateTx, x developmentState, actor string, c domain.DevelopmentCommand, mode string, plan domain.Plan, steps []domain.Step) (domain.DevelopmentActivation, error) {
	var result domain.DevelopmentActivation
	calls, err := tx.ReadBudget(ctx, x.Run.ID)
	if err != nil {
		return result, err
	}
	timed, err := tx.ReadModelTimeBudget(ctx, x.Run.ID)
	if err != nil {
		return result, err
	}
	if err := developmentCapacity(calls, plan); err != nil {
		return result, err
	}
	next := x.Run
	if next.Status == domain.RunWaiting {
		facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
		if err := domain.CheckRunTransition(next.Status, domain.RunActive, facts); err != nil {
			return result, err
		}
		next.Status, next.WaitReason = domain.RunActive, ""
	}
	next.PlanRevision++
	next.Version++
	result = domain.DevelopmentActivation{RunID: next.ID, Actor: actor, ApprovalMode: mode, Command: c, Source: x.Source, PreviousRevision: x.Run.PlanRevision, Revision: next.PlanRevision, Version: next.Version, PlanSnapshot: plan.Snapshot, CallsBefore: calls, ModelTimeBefore: timed, CreatedAt: s.now().UTC().UnixMilli()}
	if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: next.ID, Revision: next.PlanRevision, Plan: plan}); err != nil {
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
	if err := tx.InsertDevelopmentActivation(ctx, result); err != nil {
		return result, err
	}
	if err := tx.CASRun(ctx, next, x.Run.Version); err != nil {
		return result, err
	}
	raw, err := domain.EncodeStrict(result)
	if err != nil {
		return result, err
	}
	err = tx.AppendEvent(ctx, domain.Event{RunID: next.ID, Kind: "development.activated", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	return result, err
}

func (s *Service) verifyDevelopmentEvidence(ctx context.Context, x developmentState) error {
	if err := s.verifyEvidence(ctx, x.Refs...); err != nil {
		return err
	}
	if err := s.verifyTerminalEvidence(ctx, x.ClosedStarts); err != nil {
		return err
	}
	outcome, err := s.verificationOutcome(ctx, x.Gate, false)
	if err != nil {
		return err
	}
	if outcome.Result != domain.Pass {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
