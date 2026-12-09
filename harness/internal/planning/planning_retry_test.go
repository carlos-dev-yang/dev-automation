package planning_test

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"reflect"
	"strings"
	"testing"
)

func TestPlanningRetryBindsFailedEvidenceIntoNewPlannerInput(t *testing.T) {
	ctx := t.Context()
	_, store, run, capability, _ := fixture(t)
	run.Request.Goal = domain.GoalValidated
	run.InputHash = run.Request.Hash()
	run.TrustSources[0].Snapshot = save(t, store, domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{developmentSettings()}})
	capability.Efforts = []string{"low", "high"}
	capability.ReportSchemas = []string{"worker-v2", "plan-v1", "evaluation-v2"}
	compiler := planning.New(store, []domain.ExecutorCapability{capability})
	parent, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "code", RequirementsClear: true, Paths: []string{"a.go"}}, "standard", "w")
	if err != nil {
		t.Fatal(err)
	}
	run.Status, run.WaitReason = domain.RunWaiting, "decision"
	failureEvidence := save(t, store, map[string]string{"reason": "unique missing acceptance criterion"})
	source := domain.PlanningRetrySource{Command: domain.PlanningRetryCommand{CommandID: "retry", ExpectedVersion: run.Version, StepID: "frame", Reason: "correct frame"}, Actor: "owner", Count: 1, ParentRevision: run.PlanRevision, ParentSnapshot: parent.Snapshot, Failure: domain.GateFailure{Reports: []domain.ArtifactRef{failureEvidence}, RunID: run.ID, StepID: "frame", PlanRevision: run.PlanRevision, BatchID: "failed", Result: domain.EvaluationResult{Result: domain.Fail}}}
	next, err := compiler.CompilePlanningRetry(ctx, run, parent, source)
	if err != nil {
		t.Fatal(err)
	}
	run.PlanRevision++
	if err := compiler.ValidatePlan(ctx, run, next); err != nil {
		t.Fatal(err)
	}
	scope := domain.InputScope{Run: run, Plan: next, Step: domain.Step{ID: "new-frame", RunID: run.ID, PlanRevision: run.PlanRevision, Spec: next.Steps[0]}, Role: "planner", Purpose: "work", Generation: 1}
	prepared, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := contextassembly.LoadStored(ctx, store, prepared.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var contract domain.ExecutionContract
	raw, err := store.Read(ctx, stored.Manifest.Contract)
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.DecodeStrict(raw, &contract); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(contract.PlanningRetry, &source) || next.BlueprintBoundary.PlanRevision != run.PlanRevision || next.BudgetCalls != parent.BudgetCalls {
		t.Fatal("failure or budget binding lost", contract, next)
	}
	if !strings.Contains(string(stored.Prompt), "unique missing acceptance criterion") || !strings.Contains(string(stored.Prompt), failureEvidence.ID) {
		t.Fatal("planner prompt omitted failure evidence")
	}
}
