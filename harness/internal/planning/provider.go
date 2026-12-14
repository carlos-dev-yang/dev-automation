package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"reflect"
	"slices"
)

func (c *Compiler) read(ctx context.Context, ref domain.ArtifactRef, value any) error {
	raw, err := c.store.Read(ctx, ref)
	if err != nil {
		return err
	}
	return domain.DecodeStrict(raw, value)
}
func (c *Compiler) loadPlan(ctx context.Context, run domain.Run, plan domain.Plan) (planSnapshot, domain.WorkflowSettings, error) {
	var p planSnapshot
	var settings domain.WorkflowSettings
	if !plan.Snapshot.Valid() {
		return p, settings, domain.ErrEvidenceUnavailable
	}
	if err := c.read(ctx, plan.Snapshot, &p); err != nil {
		return p, settings, err
	}
	if err := validateImprovementSnapshot(run, p); err != nil {
		return p, settings, err
	}
	if p.Source != nil && (!p.Source.Valid() || p.Source.ProjectID != run.Request.ProjectID || p.Source.RepoID != run.Request.RepoID) {
		return p, settings, domain.ErrConflict
	}
	if p.SchemaVersion != "v2" || p.RunID != run.ID || p.PlanRevision != run.PlanRevision || !reflect.DeepEqual(p.plan(plan.Snapshot), plan) || !reflect.DeepEqual(p.Sources, run.TrustSources) {
		return p, settings, domain.ErrConflict
	}
	id, err := workflow.Select(p.Assessment)
	if err != nil || id != p.Workflow {
		return p, settings, domain.ErrInvalidRequest
	}
	settings, _, err = c.settings(ctx, p.Sources, run, p.Assessment.Paths, p.Workflow, p.Grade)
	if err != nil {
		return p, settings, err
	}
	settings, err = replaySettings(run, settings)
	if err != nil {
		return p, settings, err
	}
	settings, err = improvementSettings(run, settings)
	if err != nil {
		return p, settings, err
	}
	if !p.matchesModelTimeBudget(settings) {
		return p, settings, domain.ErrConflict
	}

	units, err := c.phaseUnits(ctx, run, p, settings)
	if err != nil {
		return p, settings, err
	}
	if p.Version != settings.Version || p.BudgetCalls != settings.BudgetCalls || p.GateReserve != settings.GateReserve || len(p.Steps) != len(units) {
		return p, settings, domain.ErrConflict
	}
	if err := c.validatePlanRequest(ctx, run, p.Input); err != nil {
		return p, settings, err
	}
	for i, step := range p.Steps {
		expected := stepSpec(units[i].Step, settings.Roles, step.Spec.WorkspaceID)
		if step.Spec.ManagedRoles == nil {
			expected.ManagedRoles = nil
		} // prior frozen plans
		if !reflect.DeepEqual(expected, step.Spec) {
			return p, settings, domain.ErrConflict
		}
	}
	return p, settings, nil
}
func (c *Compiler) loadContract(ctx context.Context, p planSnapshot, w domain.WorkflowSettings, ordinal int, unit workflow.DevelopmentUnit) (domain.ExecutionContract, error) {
	var contract domain.ExecutionContract
	if ordinal < 0 || ordinal >= len(p.Steps) {
		return contract, domain.ErrInvalidRequest
	}
	if err := c.read(ctx, p.Steps[ordinal].Contract, &contract); err != nil {
		return contract, err
	}
	if err := contract.Validate(); err != nil {
		return contract, err
	}
	step := unit.Step
	checks := step.Checks
	if checks == nil {
		checks = []domain.CheckSpec{}
	}
	expected := domain.ExecutionContract{PlanningRetry: p.PlanningRetry, Recovery: p.Recovery, ReviewDeferred: step.ReviewDeferred, Development: p.Development, Source: p.Source.Clone(), DeclaredPaths: unit.Paths, SchemaVersion: "v2", RunID: p.RunID, PlanRevision: p.PlanRevision, Workflow: p.Workflow, WorkflowVersion: p.Version, Grade: p.Grade, Input: p.Input, Sources: p.Sources, Requirements: step.Requirements, Checks: checks}
	expected.Improvement = p.Improvement
	for _, role := range w.Roles {
		if role.Role != step.Role && !slices.Contains(step.RequiredRoles, role.Role) {
			continue
		}
		bound, exists := bundleFor(p.Steps[ordinal], role.Role)
		if !exists {
			return contract, domain.ErrEvidenceUnavailable
		}
		bundle, err := skillset.LoadBundle(ctx, c.store, bound)
		if err != nil {
			return contract, err
		}
		role.BundleID = bundle.ID
		expected.Roles = append(expected.Roles, role)
	}
	if !reflect.DeepEqual(contract, expected) {
		return contract, domain.ErrConflict
	}
	return contract, nil
}
func (c *Compiler) Prepare(ctx context.Context, scope domain.InputScope) (domain.ReadyInput, error) {
	p, w, err := c.loadPlan(ctx, scope.Run, scope.Plan)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	if !scope.Source.Equal(p.Source) || scope.Step.RunID != scope.Run.ID || scope.Step.PlanRevision != scope.Run.PlanRevision || scope.Step.Ordinal < 0 || scope.Step.Ordinal >= len(p.Steps) || !reflect.DeepEqual(p.Steps[scope.Step.Ordinal].Spec, scope.Step.Spec) {
		return domain.ReadyInput{}, domain.ErrConflict
	}
	units, err := c.phaseUnits(ctx, scope.Run, p, w)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	contract, err := c.loadContract(ctx, p, w, scope.Step.Ordinal, units[scope.Step.Ordinal])
	if err != nil {
		return domain.ReadyInput{}, err
	}
	roleIndex := slices.IndexFunc(contract.Roles, func(r domain.RolePolicy) bool { return r.Role == scope.Role })
	if roleIndex < 0 {
		return domain.ReadyInput{}, domain.ErrUnauthorized
	}
	role := contract.Roles[roleIndex]
	binding := domain.ExecutionBinding{RunID: scope.Run.ID, StepID: scope.Step.ID, PlanRevision: scope.Run.PlanRevision, PlanHash: scope.Plan.ContractHash, WorkspaceID: scope.Step.Spec.WorkspaceID, Generation: scope.Generation, Role: scope.Role, Purpose: scope.Purpose}
	if scope.Batch != nil {
		binding.BatchID = scope.Batch.ID
	}
	request := contextassembly.Request{TargetBody: scope.TargetBody, PlanningContext: scope.PlanningContext, Progress: scope.Progress, Binding: &binding, Contract: contract, Role: scope.Role, Capability: c.capabilities[role.Adapter]}
	request.Input, err = c.store.Read(ctx, p.Input)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	bundleRef, exists := bundleFor(p.Steps[scope.Step.Ordinal], scope.Role)
	if !exists {
		return domain.ReadyInput{}, domain.ErrEvidenceUnavailable
	}
	request.Bundle, err = skillset.LoadBundle(ctx, c.store, bundleRef)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	if scope.Purpose == "evaluate" {
		if !validBatchScope(scope) {
			return domain.ReadyInput{}, domain.ErrConflict
		}
		request.Target = &scope.Batch.Target
	} else if scope.Role != scope.Step.Spec.Role {
		return domain.ReadyInput{}, domain.ErrUnauthorized
	}
	request.Summary, err = c.continuation(ctx, scope)
	if err != nil {
		return domain.ReadyInput{}, err
	}

	ref, err := contextassembly.Persist(ctx, c.store, request)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	return domain.ReadyInput{Manifest: ref, TimeoutMillis: role.TimeoutMillis}, nil
}
func (c *Compiler) Verify(ctx context.Context, ref domain.ArtifactRef) error {
	return contextassembly.VerifyStored(ctx, c.store, ref)
}

func bundleFor(step boundStep, role string) (domain.ArtifactRef, bool) {
	var found domain.ArtifactRef
	for _, bundle := range step.Bundles {
		if bundle.Role == role {
			if found.ID != "" {
				return domain.ArtifactRef{}, false
			}
			found = bundle.Ref
		}
	}
	return found, found.Valid()
}

func (c *Compiler) ValidatePlan(ctx context.Context, run domain.Run, plan domain.Plan) error {
	p, w, err := c.loadPlan(ctx, run, plan)
	if err != nil {
		return err
	}
	if (p.Workflow == "inquiry") != (run.Request.Goal == domain.GoalAnswer) {
		return domain.ErrInvalidRequest
	}
	units, err := c.phaseUnits(ctx, run, p, w)
	if err != nil {
		return err
	}
	for i := range p.Steps {
		if _, err := c.loadContract(ctx, p, w, i, units[i]); err != nil {
			return err
		}
	}
	return nil
}

func validBatchScope(s domain.InputScope) bool {
	b := s.Batch
	return b != nil && b.PlanningContext.Equal(s.PlanningContext) && b.ID != "" && b.RunID == s.Run.ID && b.StepID == s.Step.ID && b.PlanRevision == s.Run.PlanRevision && b.Generation == s.Generation && b.ContractHash == s.Plan.ContractHash && slices.Contains(b.Roles, s.Role) && reflect.DeepEqual(b.Roles, s.Step.Spec.RequiredRoles) && reflect.DeepEqual(b.Requirements, s.Step.Spec.Requirements) && reflect.DeepEqual(b.Checks, s.Step.Spec.Checks)
}

func (p planSnapshot) matchesModelTimeBudget(settings domain.WorkflowSettings) bool {
	// Old snapshots without an explicit aggregate time policy retain their
	// approved finite call/deadline envelope. An explicit limit cannot opt out.
	if p.ModelTimeBudgetMillis == 0 && p.ModelTimeGateReserveMillis == 0 && settings.ModelTimeBudgetMillis == 0 {
		return true
	}
	budget, err := settings.ModelTimeBudget()
	return err == nil && p.ModelTimeBudgetMillis == budget.Limit && p.ModelTimeGateReserveMillis == budget.GateReserve
}

func (c *Compiler) validatePlanRequest(ctx context.Context, run domain.Run, input domain.ArtifactRef) error {
	var request domain.IntakeRequest
	if err := c.read(ctx, input, &request); err != nil {
		return err
	}
	if request.Hash() != run.InputHash || request.Hash() != run.Request.Hash() {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
