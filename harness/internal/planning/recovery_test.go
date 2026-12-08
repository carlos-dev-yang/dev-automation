package planning_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func checkRecoveryProposal(t *testing.T, c *planning.Compiler, store *evidencefs.Store, run domain.Run, parent domain.Plan, ref domain.ArtifactRef, root string) {
	t.Helper()
	ctx := context.Background()
	run.Status, run.WaitReason = domain.RunWaiting, "decision"
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: run.Request.RepoID, OID: "failed-final-commit"}}
	failed := domain.GateFailure{RunID: run.ID, StepID: "final-step", StepName: "final", PlanRevision: run.PlanRevision, BatchID: "failed-final", BatchVersion: 3, Candidate: domain.Candidate{StepID: "final-step", AttemptID: "last-worker", PlanRevision: run.PlanRevision, Generation: 1, Target: target, Manifest: ref, Report: ref}, Result: domain.EvaluationResult{Result: domain.Fail, Reasons: []string{"full check failed"}}, Checks: []domain.CheckResult{{ID: "full", Target: target, DefinitionHash: parent.Steps[len(parent.Steps)-1].Checks[0].DefinitionHash, Verdict: domain.Fail, Output: ref}}}
	publicReport := save(t, store, domain.Report{SchemaVersion: "v2", Role: "a", Target: target, ContractHash: parent.ContractHash, Result: domain.Fail, Coverage: domain.Coverage{Reviewed: []string{"VR-a"}, Unreviewed: []string{}}, Findings: []domain.Finding{{Severity: domain.Critical, Message: "stop timed-out calls before retry"}}, EvidenceRefs: []string{ref.ID}})
	failed.Reports = []domain.ArtifactRef{publicReport}
	source := domain.DevelopmentRecoverySource{ParentSnapshot: parent.Snapshot, ParentRevision: run.PlanRevision, Sequence: 1, OriginStep: "final", ExecutedThrough: "final", Failure: failed}
	derived, err := c.RecoverySource(ctx, run, parent, failed)
	if err != nil || !reflect.DeepEqual(derived, source) {
		t.Fatal("initial failure source not derived from approved plan", derived, err)
	}
	queued := run
	queued.WaitReason = "recovery"
	queuedSource, err := c.RecoverySource(ctx, queued, parent, failed)
	if err != nil || !reflect.DeepEqual(queuedSource, source) {
		t.Fatal("queued preparation lost source", queuedSource, err)
	}
	queuedPlan, err := c.CompileRecovery(ctx, queued, parent, source)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*domain.GateFailure){
		"source_changed":   func(f *domain.GateFailure) { f.SourceChanged = true },
		"unknown_step":     func(f *domain.GateFailure) { f.StepName = "missing" },
		"foreign_revision": func(f *domain.GateFailure) { f.PlanRevision-- },
	} {
		bad := failed
		change(&bad)
		if _, err := c.RecoverySource(ctx, run, parent, bad); err == nil {
			t.Fatal("unsafe automatic source", name)
		}
	}
	original := run
	recovery, err := c.CompileRecovery(ctx, run, parent, source)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(queuedPlan, recovery) {
		t.Fatal("wait reason changed compiled contract")
	}
	if !reflect.DeepEqual(run, original) || recovery.Recovery == nil || !reflect.DeepEqual(recovery.Development, parent.Development) || recovery.BudgetCalls != parent.BudgetCalls || len(recovery.Steps) != 2 || recovery.Steps[0].Name != "recovery:final" || recovery.Steps[1].Name != "final" {
		t.Fatal("recovery reset policy or history", recovery)
	}
	next := run
	next.PlanRevision++
	next.Status, next.WaitReason = domain.RunActive, ""
	if err := c.ValidatePlan(ctx, next, recovery); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidatePlan(ctx, run, recovery); err == nil {
		t.Fatal("proposal activated itself")
	}
	scope := domain.InputScope{Run: next, Plan: recovery, Step: domain.Step{ID: "repair", RunID: run.ID, PlanRevision: next.PlanRevision, Spec: recovery.Steps[0]}, Role: "worker", Purpose: "work", Generation: 1}
	input, err := c.Prepare(ctx, scope)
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
	if contract.Recovery == nil || !reflect.DeepEqual(contract.Recovery, &source) || loaded.Manifest.Progress != nil || loaded.Manifest.Requested.Effort != "low" || !reflect.DeepEqual(contract.DeclaredPaths, []string{"a.go", "b.go"}) {
		t.Fatal("failed baseline claimed accepted progress or policy changed", contract, loaded.Manifest)
	}
	checkRecoveryStart(t, store, scope, input, loaded)
	for _, text := range []string{"failed-final-commit", "full check failed", "stop timed-out calls before retry", "stop within two retries for a", "stop within two retries for b"} {
		if !bytes.Contains(loaded.Prompt, []byte(text)) {
			t.Fatal("repair lost failure or observable condition", text)
		}
	}
	for name, change := range map[string]func(*domain.DevelopmentRecoverySource){
		"source changed":    func(s *domain.DevelopmentRecoverySource) { s.Failure.SourceChanged = true },
		"different parent":  func(s *domain.DevelopmentRecoverySource) { s.ParentSnapshot = ref },
		"different origin":  func(s *domain.DevelopmentRecoverySource) { s.OriginStep = "slice:a" },
		"false frontier":    func(s *domain.DevelopmentRecoverySource) { s.ExecutedThrough = "slice:a" },
		"budget reset":      func(s *domain.DevelopmentRecoverySource) { s.Sequence = 0 },
		"foreign candidate": func(s *domain.DevelopmentRecoverySource) { s.Failure.Candidate.PlanRevision-- },
	} {
		bad := source
		change(&bad)
		if _, err := c.CompileRecovery(ctx, run, parent, bad); err == nil {
			t.Fatal("unsafe recovery compiled", name)
		}
	}
	// A second repair keeps the original Blueprint and the immediate predecessor;
	// it must not reinterpret revision 2's proposal as a new Gate 0 approval.
	second := source
	second.ParentSnapshot, second.ParentRevision, second.Sequence = recovery.Snapshot, next.PlanRevision, 2
	second.Failure.StepName = "recovery:final"
	second.Failure.StepID, second.Failure.Candidate.StepID = "repair-step", "repair-step"
	second.Failure.BatchID, second.Failure.Candidate.AttemptID = "failed-repair", "repair-worker"
	second.Failure.PlanRevision = next.PlanRevision
	second.Failure.Candidate.PlanRevision = next.PlanRevision
	next.Status, next.WaitReason = domain.RunWaiting, "decision"
	derived, err = c.RecoverySource(ctx, next, recovery, second.Failure)
	if err != nil || !reflect.DeepEqual(derived, second) {
		t.Fatal("repair failure lost original origin", derived, err)
	}
	secondPlan, err := c.CompileRecovery(ctx, next, recovery, second)
	if err != nil || !reflect.DeepEqual(secondPlan.Development, parent.Development) {
		t.Fatal("repair retry lost original approval lineage", err)
	}
	third := second
	third.ParentSnapshot, third.ParentRevision, third.Sequence = secondPlan.Snapshot, next.PlanRevision+1, 3
	third.Failure.PlanRevision++
	third.Failure.Candidate.PlanRevision++
	next.PlanRevision++
	if _, err := c.RecoverySource(ctx, next, secondPlan, third.Failure); !errors.Is(err, domain.ErrRecoveryExhausted) {
		t.Fatal("exhausted automatic recovery not distinguished", err)
	}
	if _, err := c.CompileRecovery(ctx, next, secondPlan, third); err == nil {
		t.Fatal("recovery revision reset cumulative bound")
	}
	for _, ref := range []domain.ArtifactRef{parent.Snapshot, publicReport} {
		data, err := store.Read(ctx, ref)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "objects", ref.Hash)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if _, err := contextassembly.LoadStored(ctx, store, input.Manifest); err == nil {
			t.Fatal("repair restored without failure/history evidence", ref)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRepeatedRecoveryCompilerRetainsParentExecutionFrontier(t *testing.T) {
	ctx := context.Background()
	_, store, run, capability, _ := fixture(t)
	run.Request.Goal = domain.GoalValidated
	run.InputHash = run.Request.Hash()
	run.TrustSources[0].Snapshot = save(t, store, domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{developmentSettings()}})
	capability.Efforts = []string{"low", "high"}
	capability.ReportSchemas = []string{"worker-v2", "plan-v1", "evaluation-v2"}
	c := planning.New(store, []domain.ExecutorCapability{capability})
	parent, err := c.Compile(ctx, run, workflow.Assessment{Intent: "code", RequirementsClear: true, Paths: []string{"a.go", "b.go"}}, "standard", "w")
	if err != nil {
		t.Fatal(err)
	}
	b := domain.Blueprint{SchemaVersion: "blueprint-v1", RunID: run.ID, PlanRevision: 1, Goals: []string{"bounded behavior"}, NonGoals: []string{}, FullChecks: []string{"full"}, FinalReviewScope: []string{"VR-a", "VR-b"}, UnresolvedDecisions: []string{}, RecoveryAttempts: 2, CheckpointGroups: []domain.BlueprintCheckpoint{{ID: "area", SliceIDs: []string{"a"}, RecoveryScope: []string{"a"}, Checks: []string{"fast"}}}}
	for _, id := range []string{"a", "b"} {
		b.AcceptanceRequirements = append(b.AcceptanceRequirements, domain.BlueprintRequirement{ID: "VR-" + id, Expectation: "observable " + id, EvidenceKind: "check"})
		b.Slices = append(b.Slices, domain.BlueprintSlice{ID: id, Goal: "implement " + id, Paths: []string{id + ".go"}, DependsOn: []string{}, VRIDs: []string{"VR-" + id}, FastChecks: []string{"fast"}, DoneConditions: []domain.BlueprintCondition{{VRID: "VR-" + id, Expectation: "observable " + id, Checks: []string{"fast"}}}})
	}
	b.Slices[0].CheckpointAfter = "area"
	b.Slices[1].DependsOn = []string{"a"}
	body := save(t, store, b)
	frame := save(t, store, domain.Frame{SchemaVersion: "frame-v1", RunID: run.ID, PlanRevision: 1, Goals: b.Goals, AcceptanceCriteria: []string{"observable a and b"}, Constraints: []string{}, UnresolvedDecisions: []string{}})
	public := func(id string, ref domain.ArtifactRef) domain.PlanningContext {
		return domain.PlanningContext{Body: ref, Candidate: domain.Candidate{StepID: domain.StepID(id), AttemptID: domain.AttemptID(id + "-producer"), PlanRevision: 1, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}}}
	}
	run.Status = domain.RunActive
	parent, err = c.CompileDevelopment(ctx, run, parent, domain.DevelopmentSource{PlanningSnapshot: parent.Snapshot, Frame: public("frame", frame), Blueprint: public("gate0", body), GateBatchID: "approved", GateBatchVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	run.PlanRevision = 2
	run.Status, run.WaitReason = domain.RunWaiting, "decision"
	for i, failedName := range []string{"final", "checkpoint:area"} {
		failure := domain.GateFailure{RunID: run.ID, StepID: domain.StepID(failedName), StepName: failedName, PlanRevision: run.PlanRevision, BatchID: failedName, BatchVersion: 1, Result: domain.EvaluationResult{Result: domain.Fail}, Checks: []domain.CheckResult{}, Candidate: domain.Candidate{StepID: domain.StepID(failedName), AttemptID: "producer", PlanRevision: run.PlanRevision, Generation: 1, Manifest: body, Report: body, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: run.Request.RepoID, OID: "failed"}}}}
		source := domain.DevelopmentRecoverySource{ParentSnapshot: parent.Snapshot, ParentRevision: run.PlanRevision, Sequence: i + 1, OriginStep: failedName, ExecutedThrough: "final", Failure: failure}
		derived, err := c.RecoverySource(ctx, run, parent, failure)
		if err != nil || !reflect.DeepEqual(derived, source) {
			t.Fatal("automatic source forgot executed frontier", derived, err)
		}
		next, err := c.CompileRecovery(ctx, run, parent, source)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			if len(next.Steps) != 3 || next.Steps[0].Name != "recovery:checkpoint:area" || next.Steps[1].Name != "checkpoint:area" || next.Steps[2].Name != "final" {
				t.Fatal("already executed b reissued after checkpoint failure", next.Steps)
			}
			bad := source
			bad.ExecutedThrough = "checkpoint:area"
			if _, err := c.CompileRecovery(ctx, run, parent, bad); err == nil {
				t.Fatal("caller discarded parent execution history")
			}
		}
		parent = next
		run.PlanRevision++
	}
}
