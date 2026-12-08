package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestInitialPlanRegistrationCannotActivateDevelopmentExecution(t *testing.T) {
	state, svc, previous := plannedRun(t)
	ctx := context.Background()
	request := previous.Request
	request.ExternalKey = "new-development"
	run, err := svc.Submit(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	ref := domain.ArtifactRef{ID: "sha256:" + hash, Hash: hash, Size: 1}
	public := func(id string) domain.PlanningContext {
		return domain.PlanningContext{Body: ref, Candidate: domain.Candidate{StepID: domain.StepID(id), AttemptID: domain.AttemptID(id), PlanRevision: 1, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}}}
	}
	plan := domain.Plan{Workflow: "dev-feature", Version: "v2.4", Phase: "execution", ContractHash: "contract", InputRef: "source", BudgetCalls: 5, GateReserve: 2, BlueprintBoundary: &domain.BlueprintBoundary{RunID: run.ID, PlanRevision: 1, Paths: []string{"a.go"}, Checks: []domain.CheckSpec{}}, Development: &domain.DevelopmentSource{PlanningSnapshot: ref, Frame: public("frame"), Blueprint: public("gate0"), GateBatchID: "claimed-pass", GateBatchVersion: 1}, Steps: []domain.StepSpec{{Name: "slice:a", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000}}}
	if err := plan.Validate(); err != nil {
		t.Fatal("fixture should exercise activation boundary", err)
	}
	if _, err := svc.SetPlan(ctx, run.ID, "owner", run.Version, plan); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("initial plan path bypassed Gate 0 and preserved-budget activation", err)
	}
	got, err := state.ReadRun(ctx, run.ID)
	if err != nil || got.Status != domain.RunPlanning || got.Version != run.Version {
		t.Fatal("rejection changed Run", got, err)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { _, err := tx.ReadBudget(ctx, run.ID); return err }); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("rejected activation allocated budget", err)
	}
}
