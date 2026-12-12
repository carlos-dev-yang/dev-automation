package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"strings"
	"testing"
)

type mutationBuilder struct{ source domain.SourceBinding }

func (*mutationBuilder) Supports(domain.Run) bool { return true }
func (b *mutationBuilder) ProposePlan(_ context.Context, _ domain.Run, w domain.WorkspaceID, source domain.SourceBinding) (domain.Plan, error) {
	b.source = source
	return domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "approved", InputRef: "input", BudgetCalls: 4, GateReserve: 2, Steps: []domain.StepSpec{{Name: "change", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: w, TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}, Requirements: []string{"scope"}, Checks: []domain.CheckSpec{{ID: "test", Version: "1", Command: "test", Required: true, TimeoutMillis: 1000, DefinitionHash: "trusted"}}}}}, nil
}

type mutationResolver struct {
	oid   string
	calls int
}

func (r *mutationResolver) ResolveStableCommit(context.Context, domain.Project) (string, error) {
	r.calls++
	return r.oid, nil
}

func TestMutationPlanningPinsWorktreeBaseBeforePlanAndDoesNotUseSharedView(t *testing.T) {
	state, svc, _ := plannedRun(t)
	ctx := context.Background()
	run, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "mutation", ProjectID: "p", RepoID: "r", Text: "change", Goal: domain.GoalValidated})
	if err != nil {
		t.Fatal(err)
	}
	builder := &mutationBuilder{}
	resolver := &mutationResolver{oid: strings.Repeat("a", 40)}
	driver := kernel.NewPlanningDriver(svc, builder, resolver)
	if err := driver.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	resource, err := state.ReadResource(ctx, "workspace:"+string(run.ID))
	if err != nil || resource.State != "planned" || resource.Worktree.BaseOID != resolver.oid {
		t.Fatal(resource, err)
	}
	if _, err := svc.BeginWorkspacePreparation(ctx, resource.EffectID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordWorkspacePrepared(ctx, resource.EffectID, resource.Worktree); err != nil {
		t.Fatal(err)
	}
	resolver.oid = strings.Repeat("b", 40)
	if err := driver.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunActive || resolver.calls != 1 || builder.source.Valid() {
		t.Fatal(current, resolver, builder, err)
	}
	final, err := state.ReadResource(ctx, resource.ID)
	if err != nil || final.Worktree.BaseOID != strings.Repeat("a", 40) {
		t.Fatal(final, err)
	}
	if _, err := state.ReadResource(ctx, "stable:p"); err == nil {
		t.Fatal("mutation prepared stable view")
	}
}

func TestMovedExplorationCannotPrepareWorkspace(t *testing.T) {
	state, svc, _ := plannedRun(t)
	ctx := context.Background()
	routing := &domain.RoutingRequest{RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "change", Paths: []string{"src"}, SingleSlice: true, RequirementsClear: true}, Scope: &domain.ScopeReview{OID: strings.Repeat("a", 40)}}
	run, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "moved", ProjectID: "p", RepoID: "r", Text: "change", Goal: domain.GoalValidated, Routing: routing})
	if err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewPlanningDriver(svc, &mutationBuilder{}, &mutationResolver{oid: strings.Repeat("b", 40)})
	if err := driver.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunWaiting || current.WaitReason != "evidence_unavailable" {
		t.Fatal(current.Status, current.WaitReason, err)
	}
	if _, err := state.ReadResource(ctx, "workspace:"+string(run.ID)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
}
