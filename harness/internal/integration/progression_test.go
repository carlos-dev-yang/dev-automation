package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"testing"
)

// T03/T09: the next gate inherits the accepted candidate, never allocates a worker.
func TestAcceptedStepAdvancesToGateWithoutAnotherWorker(t *testing.T) {
	check := domain.CheckSpec{ID: "verify", Version: "1", Command: "go", TimeoutMillis: 1000, Required: true, DefinitionHash: "approved"}
	specs := []domain.StepSpec{{Name: "slice", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}}, {Name: "full", Kind: domain.StepGate, Role: "gate", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}}}
	store, _, run := plannedRunWithSteps(t, specs)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	if err := svc.AdvancePlan(ctx, run.ID); err == nil {
		t.Fatal("advanced before predecessor accepted")
	}
	ref := evidence(t, fs, "worker and check evidence")
	a := finishWorker(t, store, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "candidate"}}
	if err := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	for stage := 0; stage < 2; stage++ {
		if stage == 1 {
			if err := svc.AdvancePlan(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			ids, _ = store.FindActionCandidates(ctx, 10)
			if len(ids) != 1 {
				t.Fatalf("gate not ready: %v", ids)
			}
			if _, err := svc.Claim(ctx, ids[0]); err == nil {
				t.Fatal("gate created worker")
			}
		}
		batch, err := svc.BeginVerification(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.BeginCheck(ctx, batch.ID, "verify"); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: "verify", Target: target, DefinitionHash: "approved", Verdict: domain.Pass, Output: ref}); err != nil {
			t.Fatal(err)
		}
		verdict, err := svc.FinishVerification(ctx, batch.ID, target)
		if err != nil || verdict.Result != domain.Pass {
			t.Fatalf("stage %d: %+v %v", stage, verdict, err)
		}
	}
	attempts, _ := store.Attempts(ctx, run.ID)
	if len(attempts) != 1 {
		t.Fatalf("gate created worker: %d", len(attempts))
	}
	done, err := svc.FinishRun(ctx, run.ID)
	if err != nil || done.Status != domain.RunDone {
		t.Fatalf("final gate: %+v %v", done, err)
	}
}
