package planning

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

// CompileRecovery proposes a new revision. The kernel must separately verify
// the actual failed boundary, reservations, evidence and cumulative spending.
func (c *Compiler) CompileRecovery(ctx context.Context, run domain.Run, parent domain.Plan, source domain.DevelopmentRecoverySource) (domain.Plan, error) {
	if run.Status != domain.RunWaiting || run.WaitReason != "decision" || run.CancelRequested || parent.Phase != "execution" || parent.BlueprintBoundary == nil || source.ParentSnapshot != parent.Snapshot || !source.Valid(run.ID, run.PlanRevision+1, parent.BlueprintBoundary.PlanRevision) {
		return domain.Plan{}, domain.ErrConflict
	}
	p, w, err := c.loadPlan(ctx, run, parent)
	if err != nil {
		return domain.Plan{}, err
	}
	p.PlanRevision++
	p.Recovery = &source
	p.Steps = nil
	next := run
	next.PlanRevision++
	units, err := c.phaseUnits(ctx, next, p, w)
	if err != nil {
		return domain.Plan{}, err
	}
	_, skills, err := c.settings(ctx, p.Sources, run.Request.ProjectID, p.Workflow, p.Grade)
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
		bound, err := c.bindStep(ctx, next, w, unit.Step, unit.Paths, parent.Steps[0].WorkspaceID, p.Input, skills, catalog, nil, p.Development, &source)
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

func (c *Compiler) validateRecoveryParent(ctx context.Context, run domain.Run, p planSnapshot, b domain.Blueprint, w domain.WorkflowSettings) error {
	r := p.Recovery
	if p.BlueprintBoundary == nil || !r.Valid(run.ID, p.PlanRevision, p.BlueprintBoundary.PlanRevision) {
		return domain.ErrConflict
	}
	var parent planSnapshot
	if err := c.read(ctx, r.ParentSnapshot, &parent); err != nil {
		return err
	}
	if err := parent.plan(r.ParentSnapshot).Validate(); err != nil {
		return err
	}
	if parent.RunID != p.RunID || parent.PlanRevision != r.ParentRevision || parent.Phase != "execution" || !sameRecoveryPolicy(parent, p) || r.Failure.Candidate.Target.Commit.RepoID != run.Request.RepoID {
		return domain.ErrConflict
	}
	if !reflect.DeepEqual(parent.Development, p.Development) || !reflect.DeepEqual(parent.BlueprintBoundary, p.BlueprintBoundary) || !reflect.DeepEqual(parent.Assessment, p.Assessment) || !reflect.DeepEqual(parent.Sources, p.Sources) || !parent.Source.Equal(p.Source) {
		return domain.ErrConflict
	}
	sequence := 1
	if parent.Recovery != nil {
		sequence = parent.Recovery.Sequence + 1
	}
	if r.Sequence != sequence {
		return domain.ErrConflict
	}
	failed := slices.IndexFunc(parent.Steps, func(s boundStep) bool { return s.Spec.Name == r.Failure.StepName })
	if failed < 0 {
		return domain.ErrConflict
	}
	origin := r.Failure.StepName
	if strings.HasPrefix(origin, "recovery:") {
		if parent.Recovery == nil || origin != "recovery:"+parent.Recovery.OriginStep {
			return domain.ErrConflict
		}
		origin = parent.Recovery.OriginStep
	}
	if r.OriginStep != origin {
		return domain.ErrConflict
	}
	if err := validateRecoveryFrontier(parent, p, b, w); err != nil {
		return err
	}
	for _, step := range p.Steps {
		if step.Spec.WorkspaceID != parent.Steps[failed].Spec.WorkspaceID {
			return domain.ErrConflict
		}
	}
	return c.verifyRecoveryEvidence(ctx, r)
}

func validateRecoveryFrontier(parent, next planSnapshot, b domain.Blueprint, w domain.WorkflowSettings) error {
	units, err := workflow.ExpandDevelopment(b, *next.BlueprintBoundary, w)
	if err != nil {
		return err
	}
	index := func(name string) int {
		return slices.IndexFunc(units, func(u workflow.DevelopmentUnit) bool { return u.Step.Name == name })
	}
	frontier := index(next.Recovery.OriginStep)
	if frontier < 0 {
		return domain.ErrConflict
	}
	if parent.Recovery != nil {
		previous := index(parent.Recovery.ExecutedThrough)
		if previous < 0 {
			return domain.ErrConflict
		}
		frontier = max(frontier, previous)
	}
	if next.Recovery.ExecutedThrough != units[frontier].Step.Name {
		return domain.ErrConflict
	}
	return nil
}

func sameRecoveryPolicy(parent, next planSnapshot) bool {
	return parent.Workflow == next.Workflow && parent.Input == next.Input && parent.Grade == next.Grade && parent.Version == next.Version && parent.BudgetCalls == next.BudgetCalls && parent.GateReserve == next.GateReserve && parent.ModelTimeBudgetMillis == next.ModelTimeBudgetMillis && parent.ModelTimeGateReserveMillis == next.ModelTimeGateReserveMillis
}

func (c *Compiler) verifyRecoveryEvidence(ctx context.Context, r *domain.DevelopmentRecoverySource) error {
	for _, ref := range r.EvidenceRefs() {
		if err := c.store.Verify(ctx, ref); err != nil {
			return err
		}
	}
	return nil
}
