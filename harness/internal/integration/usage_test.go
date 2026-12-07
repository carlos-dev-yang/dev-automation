package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"testing"
)

func TestCollectionPersistsUsageOnceAndRejectsConflictingReplay(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	claim, err := svc.Claim(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	effects, _ := store.PendingEffects(ctx, 10)
	if _, err := svc.BeginStart(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "usage-owner"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	ref := evidence(t, fs, "durable provider transcript")
	if err := svc.RegisterEvidence(ctx, ref); err != nil {
		t.Fatal(err)
	}
	usage := domain.ExecutionUsage{SourceKey: "provider-total-v1", InputTokens: domain.KnownInt64{Known: true, Value: 12}, OutputTokens: domain.KnownInt64{Known: true, Value: 4}}
	result := domain.CollectedResult{CleanupComplete: true, OutputRef: ref.ID, TranscriptRef: ref.ID, Usage: usage}
	missing := result
	missing.TranscriptRef = ""
	if err := svc.RecordCollected(ctx, claim.Attempt.ID, missing); err == nil {
		t.Fatal("usage without provenance")
	}
	for range 2 {
		if err := svc.RecordCollected(ctx, claim.Attempt.ID, result); err != nil {
			t.Fatal(err)
		}
	}
	attempts, err := store.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 || attempts[0].Usage != usage {
		t.Fatal(attempts, err)
	}
	budget, err := store.ReadBudget(ctx, run.ID)
	if err != nil || budget.Spent != 1 || budget.Reserved != 0 {
		t.Fatal("usage replay double-counted invocation", budget, err)
	}
	if _, err := svc.ReadUsage(ctx, run.ID, "other"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign usage disclosed", err)
	}
	rows, err := svc.ReadUsage(ctx, run.ID, "owner")
	if err != nil || len(rows) != 1 || rows[0].Usage != usage || rows[0].Transcript.ID != ref.ID {
		t.Fatal(rows, err)
	}
	result.Usage.InputTokens.Value++
	if err := svc.RecordCollected(ctx, claim.Attempt.ID, result); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("changed usage overwrote settled record", err)
	}
}
