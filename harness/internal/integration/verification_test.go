package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// T09/T10/T21: check -> independent evaluator attempts -> complete fan-in, all bound to the candidate.
func TestVerificationBatchWaitsForChecksAndBothCollectedEvaluators(t *testing.T) {
	for _, scenario := range []string{"pass", "lost_formal_result", "lost_roles", "lost_assignment", "cancel", "missing_evidence", "stale_candidate", "invalid_b", "cleanup_recovery", "evaluator_dirty", "report_gap", "delayed_cleanup"} {
		t.Run(scenario, func(t *testing.T) { verifyScenario(t, scenario) })
	}
}
func verifyScenario(t *testing.T, scenario string) {
	store, _, run := plannedRunWithChecks(t, []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Args: []string{"test", "./..."}, TimeoutMillis: 1000, Required: true, DefinitionHash: "trusted-check"}})
	ctx := context.Background()
	root := t.TempDir()
	fs, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	ref := evidence(t, fs, "manifest report and test log")
	worker := finishWorker(t, store, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
	if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AllocateEvaluators(ctx, batch.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("evaluators bypassed check: %v", err)
	}
	if _, err := svc.BeginCheck(ctx, batch.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: "test", Target: target, DefinitionHash: "trusted-check", Verdict: domain.Pass, Output: ref}); err != nil {
		t.Fatal(err)
	}
	allocated, err := svc.AllocateEvaluators(ctx, batch.ID)
	if err != nil || len(allocated) != 2 {
		t.Fatalf("A/B allocation: %v %v", allocated, err)
	}
	if allocated[0].ID == allocated[1].ID || allocated[0].Mutable || allocated[1].Mutable {
		t.Fatal("A/B share execution identity or mutate")
	}
	for _, a := range allocated {
		effects, _ := store.PendingEffects(ctx, 100)
		var start domain.Effect
		for _, e := range effects {
			if e.AttemptID == a.ID && e.Kind == "start_attempt" {
				start = e
			}
		}
		if _, err := svc.BeginStart(ctx, start.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordStart(ctx, start.ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: string(a.ID)}}); err != nil {
			t.Fatal(err)
		}

	}
	var delayed domain.ArtifactRef
	for i, a := range allocated {
		report := domain.Report{SchemaVersion: "v2", Role: a.Role, Target: target, ContractHash: "sha256:contract", Result: domain.Pass, Coverage: domain.Coverage{Reviewed: []string{}, Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{ref.ID}}
		raw, _ := json.Marshal(report)
		if scenario == "invalid_b" && i == 1 {
			raw = []byte(`{"result":"PASS"}`)
		}
		reportRef := evidence(t, fs, string(raw))
		if err := svc.RegisterEvidence(ctx, reportRef); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordEvaluationOutput(ctx, a.ID, reportRef); err == nil {
			t.Fatal("uncollected evaluator accepted")
		}
		if err := svc.RecordStopped(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if (scenario == "cleanup_recovery" || scenario == "delayed_cleanup") && i == 0 {
			if err := svc.RecordCollected(ctx, a.ID, domain.CollectedResult{}); err != nil {
				t.Fatal(err)
			}
			waiting, _ := store.ReadRun(ctx, run.ID)
			if waiting.WaitReason != "cleanup_required" {
				t.Fatal("cleanup blocker lost")
			}
		}
		if scenario == "delayed_cleanup" && i == 0 {
			delayed = reportRef
			continue
		}
		if err := svc.RecordCollected(ctx, a.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: reportRef.ID, Dirty: scenario == "evaluator_dirty" && i == 0}); err != nil {
			t.Fatal(err)
		}
		if scenario != "report_gap" && scenario != "delayed_cleanup" {
			if err := svc.RecordEvaluationOutput(ctx, a.ID, reportRef); err != nil {
				t.Fatal(err)
			}
		}
		if i == 0 {
			if _, err := svc.FinishVerification(ctx, batch.ID, target); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("accepted without B: %v", err)
			}
		}
	}
	if scenario == "delayed_cleanup" {
		if err := svc.RecordCollected(ctx, allocated[0].ID, domain.CollectedResult{CleanupComplete: true, OutputRef: delayed.ID}); err != nil {
			t.Fatal(err)
		}
	}
	switch scenario {
	case "cancel":
		if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
			t.Fatal(err)
		}
	case "missing_evidence":
		if err := os.Remove(filepath.Join(root, "objects", ref.Hash)); err != nil {
			t.Fatal(err)
		}
	case "stale_candidate":
		target.Commit.OID = "different"
	}
	result, err := svc.FinishVerification(ctx, batch.ID, target)
	if scenario == "cancel" || scenario == "stale_candidate" || scenario == "missing_evidence" {
		if err == nil {
			t.Fatalf("%s accepted: %+v", scenario, result)
		}
		if err := store.Transact(ctx, func(tx ports.StateTx) error {
			step, e := tx.ReadStep(ctx, ids[0])
			if step.Status == domain.StepAccepted {
				t.Fatal("failed acceptance persisted")
			}
			return e
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	expected := domain.Pass
	stepStatus := domain.StepAccepted
	if scenario == "invalid_b" || scenario == "evaluator_dirty" {
		expected = domain.Error
		stepStatus = domain.StepErrored
	}
	if err != nil || result.Result != expected {
		t.Fatalf("fan-in: %+v %v", result, err)
	}
	if err := store.Transact(ctx, func(tx ports.StateTx) error {
		step, err := tx.ReadStep(ctx, ids[0])
		if err == nil && step.Status != stepStatus {
			t.Fatalf("step not accepted: %+v", step)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	budget, _ := store.ReadBudget(ctx, run.ID)
	if budget.Spent != 3 || budget.Reserved != 0 {
		t.Fatalf("evaluation costs escaped ledger: %+v", budget)
	}
	if scenario == "lost_formal_result" || scenario == "lost_roles" || scenario == "lost_assignment" {
		if err := store.Transact(ctx, func(tx ports.StateTx) error {
			b, e := tx.ReadBatch(ctx, batch.ID)
			if e != nil {
				return e
			}
			switch scenario {
			case "lost_assignment":
				b.Members[1].AttemptID = b.Members[0].AttemptID
			case "lost_roles":
				b.Roles = nil
				b.Members = nil
			default:
				b.CheckResults = nil
			}
			return tx.CASBatch(ctx, b, b.Version)
		}); err != nil {
			t.Fatal(err)
		}
		restarted := testService(store, kernel.WithEvidence(fs))
		if _, err := restarted.FinishRun(ctx, run.ID); err == nil {
			t.Fatal("accepted incomplete stored PASS")
		}
		if _, err := store.ReadFinalization(ctx, run.ID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("cleanup issued", err)
		}
		return
	}
	if scenario == "pass" {
		if _, err := svc.ReadValidatedResult(ctx, run.ID, "owner"); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("unfinished result disclosed", err)
		}
		done, err := svc.FinishRun(ctx, run.ID)
		if err != nil || done.Status != domain.RunDone {
			t.Fatalf("terminal: %+v %v", done, err)
		}
		finalization, err := store.ReadFinalization(ctx, run.ID)
		if err != nil || finalization.Status != "pending" {
			t.Fatalf("missing cleanup intent: %+v %v", finalization, err)
		}
		restarted := testService(store, kernel.WithEvidence(fs))
		if _, err := restarted.FinishRun(ctx, run.ID); err != nil {
			t.Fatal(err)
		}
		effects, _ := store.PendingEffects(ctx, 100)
		count := 0
		for _, effect := range effects {
			if effect.Kind == "post_run_finalize" {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("duplicate finalization: %d", count)
		}
		if _, err := svc.ReadValidatedResult(ctx, run.ID, "other"); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("foreign result disclosed", err)
		}
		result, err := svc.ReadValidatedResult(ctx, run.ID, "owner")
		if err != nil || !result.Candidate.Target.Equal(target) || result.Verification.ID != batch.ID || result.RunID != run.ID {
			t.Fatal(result, err)
		}
		if err := os.Remove(filepath.Join(root, "objects", ref.Hash)); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ReadValidatedResult(ctx, run.ID, "owner"); !errors.Is(err, domain.ErrEvidenceUnavailable) {
			t.Fatal("lost evidence reported as valid result", err)
		}
	}

}

func TestMutatingFormalCheckCannotAllocateEvaluators(t *testing.T) {
	store, _, _ := plannedRunWithChecks(t, []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", TimeoutMillis: 1000, Required: true, DefinitionHash: "trusted"}})
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	a := finishWorker(t, store, svc, ids[0], false)
	ref := evidence(t, fs, "changed source evidence")
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
	if err := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginCheck(ctx, batch.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: "test", Target: target, DefinitionHash: "trusted", Verdict: domain.Pass, Output: ref, SourceChanged: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AllocateEvaluators(ctx, batch.ID); err == nil {
		t.Fatal("source-mutating check treated as PASS")
	}
	result, err := svc.FinishVerification(ctx, batch.ID, target)
	if err != nil || result.Result != domain.Error {
		t.Fatalf("mutation error lost: %+v %v", result, err)
	}
}
