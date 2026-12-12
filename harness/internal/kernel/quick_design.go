package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"slices"
)

type redesignProposal struct {
	run   domain.Run
	plan  domain.Plan
	steps []domain.Step
}

func (s *Service) prepareRedesign(ctx context.Context, step domain.Step) (*redesignProposal, error) {
	if s.revisionPlanner == nil || s.inputs == nil || step.Status != domain.StepRejected {
		return nil, nil
	}
	b, err := s.store.ReadBatch(ctx, step.CurrentBatchID)
	if err != nil {
		return nil, err
	}
	if quickRepairCause(b) != "design" {
		return nil, nil
	}
	r, err := s.store.ReadRun(ctx, step.RunID)
	if err != nil {
		return nil, err
	}
	if r.CancelRequested || r.Status != domain.RunActive || r.PlanRevision != step.PlanRevision {
		return nil, domain.ErrConflict
	}
	next := r
	next.PlanRevision++
	next.Status = domain.RunPlanning
	plan, err := s.revisionPlanner.ProposePlan(ctx, next, step.Spec.WorkspaceID, domain.SourceBinding{})
	if err != nil {
		return nil, err
	}
	if err := s.inputs.ValidatePlan(ctx, next, plan); err != nil {
		return nil, err
	}
	if plan.Workflow != "quick-code" || len(plan.Steps) != 1 || !slices.Contains(plan.Steps[0].Requirements, domain.RestoredIntent(next)) {
		return nil, domain.ErrConflict
	}
	a, z := step.Spec, plan.Steps[0]
	a.Requirements = nil
	z.Requirements = nil
	if !reflect.DeepEqual(a, z) {
		return nil, domain.ErrConflict
	}
	steps, err := prepareInitialSteps(plan)
	if err != nil {
		return nil, err
	}
	return &redesignProposal{run: r, plan: plan, steps: steps}, nil
}
func (s *Service) activateRedesign(ctx context.Context, tx ports.StateTx, x executionState, b domain.EvaluationBatch, p redesignProposal) error {
	if p.run.Version != x.run.Version || p.run.PlanRevision != b.PlanRevision || p.plan.ContractHash == b.ContractHash {
		return domain.ErrConflict
	}
	facts := domain.TransitionFacts{ExecutionStopped: true, ExecutionCleanupComplete: true, ReplanAuthorized: true, PlanReady: true}
	if err := domain.CheckRunTransition(x.run.Status, domain.RunPlanning, facts); err != nil {
		return err
	}
	if err := domain.CheckRunTransition(domain.RunPlanning, domain.RunActive, facts); err != nil {
		return err
	}
	next := x.run
	next.PlanRevision++
	if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: next.ID, Revision: next.PlanRevision, Plan: p.plan}); err != nil {
		return err
	}
	if err := tx.PutArtifact(ctx, p.plan.Snapshot); err != nil {
		return err
	}
	step := p.steps[0]
	step.RunID = next.ID
	step.PlanRevision = next.PlanRevision
	step.Status = domain.StepReady
	if err := tx.InsertStep(ctx, step); err != nil {
		return err
	}
	if err := tx.CASRun(ctx, next, x.run.Version); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: next.ID, Kind: "design.restored", EntityID: b.ID, Payload: p.plan.ContractHash, CreatedAt: s.now().UnixMilli()})
}
func loadDesignFailure(ctx context.Context, tx ports.StateTx, scope *domain.InputScope) error {
	if scope.Plan.Workflow != "quick-code" || scope.Run.PlanRevision < 2 || scope.Purpose != "work" {
		return nil
	}
	steps, err := tx.ReadSteps(ctx, scope.Run.ID, scope.Run.PlanRevision-1)
	if err != nil {
		return err
	}
	if len(steps) != 1 || steps[0].CurrentBatchID == "" {
		return nil
	}
	b, err := tx.ReadBatch(ctx, steps[0].CurrentBatchID)
	if err != nil {
		return err
	}
	if quickRepairCause(b) != "design" || b.RunID != scope.Run.ID || b.StepID != steps[0].ID || b.PlanRevision != scope.Run.PlanRevision-1 || !batchMatchesStep(b, steps[0]) {
		return domain.ErrEvidenceUnavailable
	}
	scope.DesignFailure = &b
	return nil
}
