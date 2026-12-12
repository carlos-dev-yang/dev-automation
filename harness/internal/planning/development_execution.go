package planning

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

// CompileDevelopment prepares a next-revision proposal, without approval,
// activation, budget changes, workspace changes, or allocation.
func (c *Compiler) CompileDevelopment(ctx context.Context, run domain.Run, parent domain.Plan, source domain.DevelopmentSource) (domain.Plan, error) {
	if (run.Status != domain.RunActive && (run.Status != domain.RunWaiting || run.WaitReason != "approval")) || run.CancelRequested || parent.Phase != "planning" || !source.Valid(run.PlanRevision) || source.PlanningSnapshot != parent.Snapshot {
		return domain.Plan{}, domain.ErrConflict
	}
	p, w, err := c.loadPlan(ctx, run, parent)
	if err != nil {
		return domain.Plan{}, err
	}
	p.Phase = "execution"
	p.PlanRevision++
	p.Development = &source
	p.Steps = nil
	next := run
	next.PlanRevision++
	units, err := c.phaseUnits(ctx, next, p, w)
	if err != nil {
		return domain.Plan{}, err
	}
	_, skills, err := c.settings(ctx, p.Sources, run, p.Assessment.Paths, p.Workflow, p.Grade)
	if err != nil {
		return domain.Plan{}, err
	}
	catalog, err := skillset.LoadSnapshot(ctx, c.store, skills)
	if err != nil {
		return domain.Plan{}, err
	}
	for _, unit := range units {
		if err := c.supportedChecks(unit.Step.Checks); err != nil {
			return domain.Plan{}, err
		}
		bound, err := c.bindStep(ctx, next, w, unit.Step, unit.Paths, parent.Steps[0].WorkspaceID, p.Input, skills, catalog, nil, &source, nil, p.PlanningRetry)
		if err != nil {
			return domain.Plan{}, err
		}
		p.Steps = append(p.Steps, bound)
	}
	ref, err := c.save(ctx, p)
	if err != nil {
		return domain.Plan{}, err
	}
	plan := p.plan(ref)
	return plan, plan.Validate()
}

func (c *Compiler) phaseUnits(ctx context.Context, run domain.Run, p planSnapshot, w domain.WorkflowSettings) ([]workflow.DevelopmentUnit, error) {
	if p.Phase == "execution" {
		b, err := c.executionBlueprint(ctx, run, p, w)
		if err != nil {
			return nil, err
		}
		if p.Recovery != nil {
			layout, err := workflow.ExpandDevelopmentRecoveryThrough(b, *p.BlueprintBoundary, w, p.Recovery.OriginStep, p.Recovery.ExecutedThrough)
			if err != nil {
				return nil, err
			}
			if p.Recovery.Sequence > layout.MaxAttempts {
				return nil, domain.ErrConflict
			}
			return layout.Units, nil
		}
		return workflow.ExpandDevelopment(b, *p.BlueprintBoundary, w)
	}
	if p.Development != nil || p.Recovery != nil {
		return nil, domain.ErrConflict
	}
	steps, err := p.phaseSteps(run, w)
	if err != nil {
		return nil, err
	}
	units := make([]workflow.DevelopmentUnit, len(steps))
	for i, step := range steps {
		units[i] = workflow.DevelopmentUnit{Step: step, Paths: p.Assessment.Paths}
	}
	return units, nil
}

func (c *Compiler) executionBlueprint(ctx context.Context, run domain.Run, p planSnapshot, w domain.WorkflowSettings) (domain.Blueprint, error) {
	var empty domain.Blueprint
	source := p.Development
	if p.Workflow != "dev-feature" || p.PlanRevision <= 1 || p.BlueprintBoundary == nil || !source.Valid(p.BlueprintBoundary.PlanRevision) {
		return empty, domain.ErrConflict
	}
	var parent planSnapshot
	if err := c.read(ctx, source.PlanningSnapshot, &parent); err != nil {
		return empty, err
	}
	if parent.Phase != "planning" || parent.Development != nil || parent.PlanRevision != p.BlueprintBoundary.PlanRevision || parent.Input != p.Input || parent.Grade != p.Grade || !reflect.DeepEqual(parent.Assessment, p.Assessment) || !reflect.DeepEqual(parent.BlueprintBoundary, p.BlueprintBoundary) {
		return empty, domain.ErrConflict
	}
	prior := run
	prior.PlanRevision = parent.PlanRevision
	_, previousSettings, err := c.loadPlan(ctx, prior, parent.plan(source.PlanningSnapshot))
	if err != nil {
		return empty, err
	}
	if !reflect.DeepEqual(w, previousSettings) {
		return empty, domain.ErrConflict
	}
	if p.Recovery == nil {
		if p.PlanRevision != parent.PlanRevision+1 {
			return empty, domain.ErrConflict
		}
	}
	for _, step := range p.Steps {
		if step.Spec.WorkspaceID != parent.Steps[0].Spec.WorkspaceID {
			return empty, domain.ErrConflict
		}
	}
	for _, context := range []domain.PlanningContext{source.Frame, source.Blueprint} {
		for _, ref := range []domain.ArtifactRef{context.Body, context.Candidate.Manifest, context.Candidate.Report} {
			if err := c.store.Verify(ctx, ref); err != nil {
				return empty, err
			}
		}
	}
	frameRaw, err := c.store.Read(ctx, source.Frame.Body)
	if err != nil {
		return empty, err
	}
	if _, err := workflow.ParseFrame(frameRaw, *p.BlueprintBoundary); err != nil {
		return empty, err
	}
	raw, err := c.store.Read(ctx, source.Blueprint.Body)
	if err != nil {
		return empty, err
	}
	b, _, err := workflow.ParseBlueprint(raw, *p.BlueprintBoundary)
	if err != nil {
		return empty, err
	}
	if p.Recovery != nil {
		if err := c.validateRecoveryParent(ctx, run, p, b, w); err != nil {
			return empty, err
		}
	}
	return b, nil
}

func (c *Compiler) DevelopmentApprovalMode(ctx context.Context, run domain.Run, parent domain.Plan) (string, error) {
	if parent.Workflow != "dev-feature" || parent.Phase != "planning" {
		return "", domain.ErrConflict
	}
	_, w, err := c.loadPlan(ctx, run, parent)
	if err != nil {
		return "", err
	}
	return w.Development.BlueprintApprovalMode, nil
}
