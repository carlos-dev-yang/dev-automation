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
	if p.SchemaVersion != "v2" || p.RunID != run.ID || p.PlanRevision != run.PlanRevision || !reflect.DeepEqual(p.plan(plan.Snapshot), plan) || !reflect.DeepEqual(p.Sources, run.TrustSources) {
		return p, settings, domain.ErrConflict
	}
	id, err := workflow.Select(p.Assessment)
	if err != nil || id != p.Workflow {
		return p, settings, domain.ErrInvalidRequest
	}
	settings, _, err = c.settings(ctx, p.Sources, run.Request.ProjectID, p.Workflow, p.Grade)
	if err != nil {
		return p, settings, err
	}
	if p.Version != settings.Version || p.BudgetCalls != settings.BudgetCalls || p.GateReserve != settings.GateReserve || len(p.Steps) != len(settings.Steps) {
		return p, settings, domain.ErrConflict
	}
	var request domain.IntakeRequest
	if err := c.read(ctx, p.Input, &request); err != nil {
		return p, settings, err
	}
	if request.Hash() != run.InputHash || request.Hash() != run.Request.Hash() {
		return p, settings, domain.ErrEvidenceUnavailable
	}
	for i, step := range p.Steps {
		if !reflect.DeepEqual(stepSpec(settings.Steps[i], settings.Roles, step.Spec.WorkspaceID), step.Spec) {
			return p, settings, domain.ErrConflict
		}
	}
	return p, settings, nil
}
func (c *Compiler) loadContract(ctx context.Context, p planSnapshot, w domain.WorkflowSettings, ordinal int) (domain.ExecutionContract, error) {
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
	step := w.Steps[ordinal]
	checks := step.Checks
	if checks == nil {
		checks = []domain.CheckSpec{}
	}
	expected := domain.ExecutionContract{SchemaVersion: "v2", RunID: p.RunID, PlanRevision: p.PlanRevision, Workflow: p.Workflow, WorkflowVersion: p.Version, Grade: p.Grade, Input: p.Input, Sources: p.Sources, Requirements: step.Requirements, Checks: checks}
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
func (c *Compiler) Prepare(ctx context.Context, scope domain.InputScope) (domain.ArtifactRef, error) {
	p, w, err := c.loadPlan(ctx, scope.Run, scope.Plan)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	if scope.Step.RunID != scope.Run.ID || scope.Step.PlanRevision != scope.Run.PlanRevision || scope.Step.Ordinal < 0 || scope.Step.Ordinal >= len(p.Steps) || !reflect.DeepEqual(p.Steps[scope.Step.Ordinal].Spec, scope.Step.Spec) {
		return domain.ArtifactRef{}, domain.ErrConflict
	}
	contract, err := c.loadContract(ctx, p, w, scope.Step.Ordinal)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	roleIndex := slices.IndexFunc(contract.Roles, func(r domain.RolePolicy) bool { return r.Role == scope.Role })
	if roleIndex < 0 {
		return domain.ArtifactRef{}, domain.ErrUnauthorized
	}
	role := contract.Roles[roleIndex]
	request := contextassembly.Request{Contract: contract, Role: scope.Role, Capability: c.capabilities[role.Adapter]}
	request.Input, err = c.store.Read(ctx, p.Input)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	bundleRef, exists := bundleFor(p.Steps[scope.Step.Ordinal], scope.Role)
	if !exists {
		return domain.ArtifactRef{}, domain.ErrEvidenceUnavailable
	}
	request.Bundle, err = skillset.LoadBundle(ctx, c.store, bundleRef)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	if scope.Purpose == "evaluate" {
		if scope.Batch == nil || scope.Batch.ContractHash != scope.Plan.ContractHash || !slices.Contains(scope.Batch.Roles, scope.Role) {
			return domain.ArtifactRef{}, domain.ErrConflict
		}
		request.Target = &scope.Batch.Target
	} else if scope.Role != scope.Step.Spec.Role {
		return domain.ArtifactRef{}, domain.ErrUnauthorized
	}
	if scope.Purpose != "work" && scope.Purpose != "evaluate" {
		return domain.ArtifactRef{}, domain.ErrUnsupported
	} // structured resume context is added separately; never omit it silently.
	return contextassembly.Persist(ctx, c.store, request)
}
func (c *Compiler) Verify(ctx context.Context, ref domain.ArtifactRef) error {
	var m domain.ExecutionInputManifest
	if err := c.read(ctx, ref, &m); err != nil {
		return err
	}
	cap, exists := c.capabilities[m.Requested.Adapter]
	if !exists {
		return domain.ErrUnsupported
	}
	_, err := contextassembly.Load(ctx, c.store, ref, cap)
	return err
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
	for i := range p.Steps {
		if _, err := c.loadContract(ctx, p, w, i); err != nil {
			return err
		}
	}
	return nil
}
