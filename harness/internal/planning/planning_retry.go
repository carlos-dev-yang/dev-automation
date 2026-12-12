package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

func (c *Compiler) CompilePlanningRetry(ctx context.Context, run domain.Run, parent domain.Plan, source domain.PlanningRetrySource) (domain.Plan, error) {
	if parent.Workflow != "dev-feature" || parent.Phase != "planning" || !source.Valid(run.ID, run.PlanRevision+1) || source.ParentRevision != run.PlanRevision || source.ParentSnapshot != parent.Snapshot {
		return domain.Plan{}, domain.ErrConflict
	}
	p, w, err := c.loadPlan(ctx, run, parent)
	if err != nil {
		return domain.Plan{}, err
	}
	p.PlanRevision++
	p.PlanningRetry = &source
	p.Steps = nil
	boundary := *p.BlueprintBoundary
	boundary.PlanRevision = p.PlanRevision
	p.BlueprintBoundary = &boundary
	next := run
	next.PlanRevision = p.PlanRevision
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
		bound, err := c.bindStep(ctx, next, w, unit.Step, unit.Paths, parent.Steps[0].WorkspaceID, p.Input, skills, catalog, nil, nil, nil, &source)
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
