package integration_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func evidence(t *testing.T, fs *evidencefs.Store, text string) domain.ArtifactRef {
	t.Helper()
	ctx := context.Background()
	staged, err := fs.Stage(ctx, bytes.NewBufferString(text), 4096)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := fs.Finalize(ctx, staged)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}
func finishWorker(t *testing.T, store *sqlite.Store, svc *kernel.Service, step domain.StepID, dirty bool, output ...domain.ArtifactRef) domain.Attempt {
	t.Helper()
	return finishWorkerWithOutcome(t, store, svc, step, dirty, "started", output...)
}
func finishWorkerWithOutcome(t *testing.T, store *sqlite.Store, svc *kernel.Service, step domain.StepID, dirty bool, outcome string, output ...domain.ArtifactRef) domain.Attempt {
	t.Helper()
	ctx := context.Background()
	claim, err := svc.Claim(ctx, step)
	if err != nil {
		t.Fatal(err)
	}
	effects, err := store.PendingEffects(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	var effect domain.Effect
	for _, e := range effects {
		if e.AttemptID == claim.Attempt.ID && e.Kind == "start_attempt" {
			effect = e
		}
	}
	if _, err := svc.BeginStart(ctx, effect.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStart(ctx, effect.ID, domain.StartObservation{Outcome: outcome, Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: string(claim.Attempt.ID)}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	outputRef := "collection-log"
	if len(output) > 0 {
		if err := svc.RegisterEvidence(ctx, output[0]); err != nil {
			t.Fatal(err)
		}
		outputRef = output[0].ID
	}
	if err := svc.RecordCollected(ctx, claim.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: outputRef, Dirty: dirty}); err != nil {
		t.Fatal(err)
	}
	return claim.Attempt
}

// T20: incomplete work gets exactly one durable finalizer, then an actionable decision.
func TestIncompleteSubmissionFinalizationLimitPersists(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ids, _ := store.FindActionCandidates(ctx, 10)
	a := finishWorker(t, store, svc, ids[0], true)
	if err := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{Dirty: true, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	// A new service simulates lost in-memory policy state.
	svc = testService(store)
	finalizer := finishWorker(t, store, svc, ids[0], true)
	if finalizer.Purpose != "submission_finalize" {
		t.Fatalf("unbounded work retry: %+v", finalizer)
	}
	if err := svc.CaptureCandidate(ctx, finalizer.ID, domain.CandidateObservation{Dirty: true, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	r, _ := store.ReadRun(ctx, run.ID)
	if r.Status != domain.RunWaiting || r.WaitReason != "decision" {
		t.Fatalf("finalization exhaustion not actionable: %+v", r)
	}
	if _, err := store.PendingDecision(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, ids[0]); err == nil {
		t.Fatal("second automatic finalizer allocated")
	}
}

// T10: files must be finalized and verified before DB candidate adoption.
func TestCandidateRequiresRealEvidenceAndCurrentCollectedAttempt(t *testing.T) {
	store, _, _ := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	a := finishWorker(t, store, svc, ids[0], false)
	ref := evidence(t, fs, "candidate manifest and report")
	observation := domain.CandidateObservation{OwnershipKnown: true, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "commit-1"}}, Manifest: ref, Report: ref}
	if err := svc.CaptureCandidate(ctx, a.ID, observation); err != nil {
		t.Fatal(err)
	}
	c, err := store.ReadCandidate(ctx, ids[0])
	if err != nil || !c.Target.Equal(observation.Target) {
		t.Fatalf("candidate: %+v %v", c, err)
	}
	observation.Manifest.Hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	observation.Manifest.ID = "sha256:" + observation.Manifest.Hash
	if err := svc.CaptureCandidate(ctx, a.ID, observation); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatalf("missing file accepted: %v", err)
	}
}
