package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestReviewIntakeCannotPersistUnreadableJSON(t *testing.T) {
	store, svc, _ := plannedRun(t)
	ctx := context.Background()
	request := domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "oversized", ProjectID: "p", RepoID: "r", Text: strings.Repeat("<", 180000), Goal: domain.GoalAnswer}
	run, err := svc.Submit(ctx, request)
	if err == nil {
		if _, err := store.ReadRun(ctx, run.ID); err != nil {
			t.Fatalf("accepted unreadable request: %v", err)
		}
		if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
			t.Fatalf("accepted unmanageable request: %v", err)
		}
	}
}
func TestReviewUnknownStartRecoveryDoesNotInventZeroUsage(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ids, _ := store.FindActionCandidates(ctx, 10)
	claim, err := svc.Claim(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	effects, _ := store.PendingEffects(ctx, 10)
	if _, err := svc.BeginStart(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "unknown"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCollected(ctx, claim.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: "recovered-log"}); err != nil {
		t.Fatal(err)
	}
	budget, _ := store.ReadBudget(ctx, run.ID)
	if budget.Reserved != 1 {
		t.Errorf("unknown usage released: %+v", budget)
	}
	r, _ := store.ReadRun(ctx, run.ID)
	if r.Status != domain.RunActive {
		t.Errorf("observed stop still waits: %+v", r)
	}
	if err := store.Transact(ctx, func(tx ports.StateTx) error {
		step, e := tx.ReadStep(ctx, ids[0])
		if step.Status != domain.StepSubmitting {
			t.Errorf("recovery cannot capture result: %+v", step)
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
}
func TestReviewArtifactTargetRequiresVerifiedBody(t *testing.T) {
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
	manifest := evidence(t, fs, "manifest and report")
	o := domain.CandidateObservation{OwnershipKnown: true, Manifest: manifest, Report: manifest, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: "missing", ContentHash: "fake"}}}
	if err := svc.CaptureCandidate(ctx, a.ID, o); err == nil {
		t.Fatal("missing target body accepted")
	}
	body := evidence(t, fs, "answer body")
	o.Body = body
	o.Target.Artifact = &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}
	if err := svc.CaptureCandidate(ctx, a.ID, o); err != nil {
		t.Fatal(err)
	}
	o.Target.Artifact.ContentHash = manifest.Hash
	if err := svc.CaptureCandidate(ctx, a.ID, o); err == nil {
		t.Fatal("mismatched body hash accepted")
	}
}
func TestReviewFinalizerDecisionProducesExecutableExplicitResume(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ids, _ := store.FindActionCandidates(ctx, 10)
	a := finishWorker(t, store, svc, ids[0], true)
	if err := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{Dirty: true, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	a = finishWorker(t, store, svc, ids[0], true)
	if err := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{Dirty: true, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	d, err := store.PendingDecision(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := store.ReadRun(ctx, run.ID)
	if err := svc.AnswerWithinScope(ctx, d.ID, "owner", r.Version, "Finish only the missing report; no feature changes."); err != nil {
		t.Fatal(err)
	}
	next, err := svc.Claim(ctx, ids[0])
	if err != nil {
		t.Fatalf("answered decision dead end: %v", err)
	}
	if next.Attempt.Purpose != "decision_resume" || next.Step.FinalizationsAllocated != 1 {
		t.Fatalf("automatic allowance reset: %+v", next)
	}
}
