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
	if run.Status != domain.RunWaiting || (run.WaitReason != "decision" && run.WaitReason != "recovery") || run.CancelRequested || parent.Phase != "execution" || parent.BlueprintBoundary == nil || source.ParentSnapshot != parent.Snapshot || !source.Valid(run.ID, run.PlanRevision+1, parent.BlueprintBoundary.PlanRevision) {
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
		bound, err := c.bindStep(ctx, next, w, unit.Step, unit.Paths, parent.Steps[0].WorkspaceID, p.Input, skills, catalog, nil, p.Development, &source, p.PlanningRetry)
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
	origin, err := recoveryOrigin(parent, r.Failure.StepName)
	if err != nil || r.OriginStep != origin {
		return domain.ErrConflict
	}
	failed := slices.IndexFunc(parent.Steps, func(s boundStep) bool { return s.Spec.Name == r.Failure.StepName })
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
	frontier, err := recoveryFrontier(parent, b, w, next.Recovery.OriginStep)
	if err != nil {
		return err
	}
	if next.Recovery.ExecutedThrough != frontier {
		return domain.ErrConflict
	}
	return nil
}

func recoveryFrontier(parent planSnapshot, b domain.Blueprint, w domain.WorkflowSettings, origin string) (string, error) {
	if parent.BlueprintBoundary == nil {
		return "", domain.ErrConflict
	}
	units, err := workflow.ExpandDevelopment(b, *parent.BlueprintBoundary, w)
	if err != nil {
		return "", err
	}
	index := func(name string) int {
		return slices.IndexFunc(units, func(u workflow.DevelopmentUnit) bool { return u.Step.Name == name })
	}
	frontier := index(origin)
	if frontier < 0 {
		return "", domain.ErrConflict
	}
	if parent.Recovery != nil {
		previous := index(parent.Recovery.ExecutedThrough)
		if previous < 0 {
			return "", domain.ErrConflict
		}
		frontier = max(frontier, previous)
	}
	return units[frontier].Step.Name, nil
}

func recoveryOrigin(parent planSnapshot, failed string) (string, error) {
	if !slices.ContainsFunc(parent.Steps, func(s boundStep) bool { return s.Spec.Name == failed }) {
		return "", domain.ErrConflict
	}
	if strings.HasPrefix(failed, "recovery:") {
		if parent.Recovery == nil || failed != "recovery:"+parent.Recovery.OriginStep {
			return "", domain.ErrConflict
		}
		return parent.Recovery.OriginStep, nil
	}
	return failed, nil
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

// RecoverySource derives lineage and the executed frontier without model calls or
// evidence writes. Failure is supplied by the kernel, which must still recheck
// durable history, ownership and budgets during activation.
func (c *Compiler) RecoverySource(ctx context.Context, run domain.Run, parent domain.Plan, failure domain.GateFailure) (domain.DevelopmentRecoverySource, error) {
	var source domain.DevelopmentRecoverySource
	if run.Status != domain.RunWaiting || (run.WaitReason != "decision" && run.WaitReason != "recovery") || run.CancelRequested || parent.Phase != "execution" {
		return source, domain.ErrConflict
	}
	p, w, err := c.loadPlan(ctx, run, parent)
	if err != nil {
		return source, err
	}
	b, err := c.executionBlueprint(ctx, run, p, w)
	if err != nil {
		return source, err
	}
	origin, err := recoveryOrigin(p, failure.StepName)
	if err != nil {
		return source, err
	}
	frontier, err := recoveryFrontier(p, b, w, origin)
	if err != nil {
		return source, err
	}
	sequence := 1
	if p.Recovery != nil {
		sequence = p.Recovery.Sequence + 1
	}
	if sequence > b.RecoveryAttempts {
		return source, domain.ErrRecoveryExhausted
	}
	source = domain.DevelopmentRecoverySource{ParentSnapshot: parent.Snapshot, ParentRevision: run.PlanRevision, Sequence: sequence, OriginStep: origin, ExecutedThrough: frontier, Failure: failure}
	if !source.Valid(run.ID, run.PlanRevision+1, b.PlanRevision) || source.Failure.Candidate.Target.Commit.RepoID != run.Request.RepoID {
		return domain.DevelopmentRecoverySource{}, domain.ErrConflict
	}
	if err := c.verifyRecoveryEvidence(ctx, &source); err != nil {
		return domain.DevelopmentRecoverySource{}, err
	}
	return source, nil
}
