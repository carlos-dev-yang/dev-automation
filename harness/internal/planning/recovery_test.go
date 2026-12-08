package planning_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
)

func checkRecoveryProposal(t *testing.T, c *planning.Compiler, store *evidencefs.Store, run domain.Run, parent domain.Plan, ref domain.ArtifactRef, root string) {
	t.Helper()
	ctx := context.Background()
	run.Status, run.WaitReason = domain.RunWaiting, "decision"
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: run.Request.RepoID, OID: "failed-final-commit"}}
	failed := domain.GateFailure{RunID: run.ID, StepID: "final-step", StepName: "final", PlanRevision: run.PlanRevision, BatchID: "failed-final", BatchVersion: 3, Candidate: domain.Candidate{StepID: "final-step", AttemptID: "last-worker", PlanRevision: run.PlanRevision, Generation: 1, Target: target, Manifest: ref, Report: ref}, Result: domain.EvaluationResult{Result: domain.Fail, Reasons: []string{"full check failed"}}, Checks: []domain.CheckResult{{ID: "full", Target: target, DefinitionHash: parent.Steps[len(parent.Steps)-1].Checks[0].DefinitionHash, Verdict: domain.Fail, Output: ref}}}
	publicReport := save(t, store, domain.Report{SchemaVersion: "v2", Role: "a", Target: target, ContractHash: parent.ContractHash, Result: domain.Fail, Coverage: domain.Coverage{Reviewed: []string{"VR-a"}, Unreviewed: []string{}}, Findings: []domain.Finding{{Severity: domain.Critical, Message: "stop timed-out calls before retry"}}, EvidenceRefs: []string{ref.ID}})
	failed.Reports = []domain.ArtifactRef{publicReport}
	source := domain.DevelopmentRecoverySource{ParentSnapshot: parent.Snapshot, ParentRevision: run.PlanRevision, Sequence: 1, OriginStep: "final", Failure: failed}
	original := run
	recovery, err := c.CompileRecovery(ctx, run, parent, source)
	if err != nil {
		t.Fatal(err)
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
	for _, text := range []string{"failed-final-commit", "full check failed", "stop timed-out calls before retry", "stop within two retries for a", "stop within two retries for b"} {
		if !bytes.Contains(loaded.Prompt, []byte(text)) {
			t.Fatal("repair lost failure or observable condition", text)
		}
	}
	for name, change := range map[string]func(*domain.DevelopmentRecoverySource){
		"source changed":    func(s *domain.DevelopmentRecoverySource) { s.Failure.SourceChanged = true },
		"different parent":  func(s *domain.DevelopmentRecoverySource) { s.ParentSnapshot = ref },
		"different origin":  func(s *domain.DevelopmentRecoverySource) { s.OriginStep = "slice:a" },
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
	secondPlan, err := c.CompileRecovery(ctx, next, recovery, second)
	if err != nil || !reflect.DeepEqual(secondPlan.Development, parent.Development) {
		t.Fatal("repair retry lost original approval lineage", err)
	}
	third := second
	third.ParentSnapshot, third.ParentRevision, third.Sequence = secondPlan.Snapshot, next.PlanRevision+1, 3
	third.Failure.PlanRevision++
	third.Failure.Candidate.PlanRevision++
	next.PlanRevision++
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
