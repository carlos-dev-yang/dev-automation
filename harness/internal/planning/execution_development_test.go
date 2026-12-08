package planning_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func TestDevelopmentExecutionProposalPinsParentAndSliceInputsWithoutActivatingRun(t *testing.T) {
	ctx := context.Background()
	_, store, run, capability, root := fixture(t)
	settings := developmentSettings()
	run.Request.Goal = domain.GoalValidated
	run.InputHash = run.Request.Hash()
	run.TrustSources[0].Snapshot = save(t, store, domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{settings}})
	capability.Efforts = []string{"low", "high"}
	capability.ReportSchemas = []string{"worker-v2", "plan-v1", "evaluation-v2"}
	compiler := planning.New(store, []domain.ExecutorCapability{capability})
	parent, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "code", RequirementsClear: true, Paths: []string{"a.go", "b.go"}}, "standard", "w")
	if err != nil {
		t.Fatal(err)
	}
	b := domain.Blueprint{SchemaVersion: "blueprint-v1", RunID: run.ID, PlanRevision: run.PlanRevision, Goals: []string{"bounded two stage behavior"}, NonGoals: []string{}, FullChecks: []string{"full"}, FinalReviewScope: []string{"VR-a", "VR-b"}, UnresolvedDecisions: []string{}, CheckpointGroups: []domain.BlueprintCheckpoint{}, RecoveryAttempts: 2}
	for _, id := range []string{"a", "b"} {
		b.AcceptanceRequirements = append(b.AcceptanceRequirements, domain.BlueprintRequirement{ID: "VR-" + id, Expectation: "bounded behavior for " + id, EvidenceKind: "check"})
		b.Slices = append(b.Slices, domain.BlueprintSlice{ID: id, Goal: "implement bounded " + id, Paths: []string{id + ".go"}, DependsOn: []string{}, VRIDs: []string{"VR-" + id}, FastChecks: []string{"fast"}, DoneConditions: []domain.BlueprintCondition{{VRID: "VR-" + id, Expectation: "stop within two retries for " + id, Checks: []string{"fast"}}}})
	}
	b.Slices[1].DependsOn = []string{"a"}
	b.AcceptanceRequirements[1].EvidenceKind = "review"
	b.Slices[1].FastChecks = []string{}
	b.Slices[1].DoneConditions[0].Checks = []string{}
	body := save(t, store, b)
	frame := save(t, store, domain.Frame{SchemaVersion: "frame-v1", RunID: run.ID, PlanRevision: run.PlanRevision, Goals: b.Goals, AcceptanceCriteria: []string{"bounded retries"}, Constraints: []string{}, UnresolvedDecisions: []string{}})
	contextFor := func(id string, ref domain.ArtifactRef) domain.PlanningContext {
		return domain.PlanningContext{Body: ref, Candidate: domain.Candidate{StepID: domain.StepID(id), AttemptID: domain.AttemptID(id + "-producer"), PlanRevision: run.PlanRevision, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}}}
	}
	source := domain.DevelopmentSource{PlanningSnapshot: parent.Snapshot, Frame: contextFor("frame", frame), Blueprint: contextFor("gate0", body), GateBatchID: "gate0-batch", GateBatchVersion: 4}
	run.Status = domain.RunActive
	mode, err := compiler.DevelopmentApprovalMode(ctx, run, parent)
	if err != nil || mode != "within_scope" {
		t.Fatal("approval mode detached from parent settings", mode, err)
	}
	original := run
	plan, err := compiler.CompileDevelopment(ctx, run, parent, source)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(run, original) || plan.Phase != "execution" || len(plan.Steps) != 3 || !plan.Steps[1].ReviewDeferred || plan.Steps[0].Name != "slice:a" || plan.BudgetCalls != parent.BudgetCalls || plan.GateReserve != parent.GateReserve {
		t.Fatal("compile activated or reset policy", plan)
	}
	waiting := run
	waiting.Status, waiting.WaitReason = domain.RunWaiting, "approval"
	waitingPlan, err := compiler.CompileDevelopment(ctx, waiting, parent, source)
	if err != nil || !reflect.DeepEqual(waitingPlan, plan) || waiting.Status != domain.RunWaiting {
		t.Fatal("pending approval changed compiled contract", err)
	}
	waiting.WaitReason = "budget"
	if _, err := compiler.CompileDevelopment(ctx, waiting, parent, source); err == nil {
		t.Fatal("unrelated wait compiled execution")
	}
	if err := compiler.ValidatePlan(ctx, run, plan); err == nil {
		t.Fatal("future revision validated as current")
	}
	next := run
	next.PlanRevision++
	if err := compiler.ValidatePlan(ctx, next, plan); err != nil {
		t.Fatal(err)
	}
	scope := domain.InputScope{Run: next, Plan: plan, Step: domain.Step{ID: "slice-a", RunID: run.ID, PlanRevision: next.PlanRevision, Spec: plan.Steps[0]}, Role: "worker", Purpose: "work", Generation: 1}
	input, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.LoadStored(ctx, store, input.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(contract.DeclaredPaths, []string{"a.go"}) || loaded.Manifest.Requested.Effort != "low" || !bytes.Contains(loaded.Prompt, []byte("stop within two retries for a")) || bytes.Contains(loaded.Prompt, []byte("stop within two retries for b")) {
		t.Fatal("Slice lost local scope or inherited planning effort/context", contract, string(loaded.Prompt))
	}

	final := plan.Steps[2]
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "completed-candidate"}}
	batch := &domain.EvaluationBatch{ID: "final-batch", RunID: run.ID, StepID: "final", PlanRevision: next.PlanRevision, Generation: 1, ContractHash: plan.ContractHash, Status: "checks", Target: target, Checks: final.Checks, Roles: final.RequiredRoles, Requirements: final.Requirements}
	for _, check := range batch.Checks {
		batch.CheckResults = append(batch.CheckResults, domain.CheckResult{ID: check.ID, Target: target, DefinitionHash: check.DefinitionHash, Verdict: domain.Pass, Output: body})
	}
	scope = domain.InputScope{Run: next, Plan: plan, Step: domain.Step{ID: "final", RunID: run.ID, PlanRevision: next.PlanRevision, Ordinal: 2, Spec: final}, Role: "a", Purpose: "evaluate", Generation: 1, Batch: batch, Candidate: &domain.Candidate{StepID: "final", PlanRevision: next.PlanRevision, Generation: 1, Target: target, Manifest: body, Report: body}}
	review, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	reviewed, err := contextassembly.LoadStored(ctx, store, review.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, expectation := range []string{"bounded behavior for a", "bounded behavior for b"} {
		if !bytes.Contains(reviewed.Prompt, []byte(expectation)) {
			t.Fatal("final reviewer lost full VR meaning", expectation)
		}
	}
	changed := plan
	changed.Steps = append([]domain.StepSpec{}, plan.Steps...)
	changed.Steps[2].RequiredRoles = []string{"a"}
	if err := compiler.ValidatePlan(ctx, next, changed); err == nil {
		t.Fatal("final B removed")
	}
	forged := source
	forged.Blueprint.Candidate.PlanRevision++
	if _, err := compiler.CompileDevelopment(ctx, run, parent, forged); err == nil {
		t.Fatal("foreign source revision compiled")
	}
	checkRecoveryProposal(t, compiler, store, next, plan, body, root)
	if err := os.Remove(filepath.Join(root, "objects", body.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := contextassembly.LoadStored(ctx, store, input.Manifest); err == nil {
		t.Fatal("execution input restored without source Blueprint")
	}
	if err := compiler.ValidatePlan(ctx, next, plan); err == nil {
		t.Fatal("execution plan ignored missing approved proposal")
	}

}
