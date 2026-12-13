package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// T04/T19: submission is acknowledged before stop/collect and a dirty question does not trigger a commit attempt.
func TestDecisionReceiptSurvivesRevokeAndResumesSameRun(t *testing.T) {
	decisionResume(t, "use stable API", true, false)
}

func TestDecisionResumeReassessesNewRisk(t *testing.T) {
	decisionResume(t, "완료 판정 변경 시 잘못된 완료를 막아 주세요", false, true)
	decisionResume(t, "use stable API", false, true)
}

func decisionResume(t *testing.T, answer string, confirmed, blocked bool) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	steps, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Claim(ctx, steps[0])
	if err != nil {
		t.Fatal(err)
	}
	effects, err := store.PendingEffects(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	start, err := svc.BeginStart(ctx, effects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "owned-process"}}); err != nil {
		t.Fatal(err)
	}
	report, err := domain.ParseWorkerReport([]byte(`{"schema_version":"v2","intent":"needs_decision","summary":"API choice","progress_ref":"dirty worktree retained","checks":[],"risks":[],"evidence_refs":[],"decision":{"question":"choose API?","options":["stable","preview"],"recommendation":"stable","impact":"Preview changes supported runtime."}}`))
	if err != nil {
		t.Fatal(err)
	}
	submission, err := report.Submission("report:fixed")
	if err != nil {
		t.Fatal(err)
	}
	submission.Dirty = true
	cmd := domain.SubmitCommand{CommandID: "q1", AttemptID: start.Attempt.ID, Token: start.Token, PlanRevision: run.PlanRevision, Generation: start.Attempt.Generation, Submission: submission}
	receipt, err := svc.SubmitAttempt(ctx, cmd)
	if err != nil || receipt.ID == "" {
		t.Fatalf("receipt before stop: %+v %v", receipt, err)
	}
	again, err := svc.SubmitAttempt(ctx, cmd)
	if err != nil || again.ID != receipt.ID {
		t.Fatalf("revoked token receipt lost: %+v %v", again, err)
	}
	cmd.Submission.Decision.Question = "changed"
	if _, err := svc.SubmitAttempt(ctx, cmd); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("conflicting receipt: %v", err)
	}
	if err := svc.RecordStopped(ctx, start.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCollected(ctx, start.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: "artifact:log", Dirty: true}); err != nil {
		t.Fatal(err)
	}
	waiting, err := store.ReadRun(ctx, run.ID)
	if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "decision" {
		t.Fatalf("question not actionable: %+v %v", waiting, err)
	}
	attempts, err := store.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatal("question allocated a finalization attempt")
	}
	decision, err := store.PendingDecision(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Details.Question != "choose API?" || len(decision.Details.Options) != 2 || decision.Details.Recommendation != "stable" || decision.Details.Impact == "" || decision.ProgressRef != "dirty worktree retained" {
		t.Fatalf("decision details lost before answering: %+v", decision)
	}
	respond := svc.AnswerDecision
	if confirmed {
		respond = svc.AnswerWithinScope
	}
	if err := respond(ctx, decision.ID, "owner", waiting.Version, answer); err != nil {
		t.Fatal(err)
	}
	before, err := store.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	next, err := svc.Claim(ctx, steps[0])
	if blocked {
		if !errors.Is(err, domain.ErrUnsupported) {
			t.Fatal("new high risk admitted without required observations", err)
		}
		after, e := store.ReadBudget(ctx, run.ID)
		if e != nil || before != after {
			t.Fatal("budget changed", e)
		}
		attempts, e := store.Attempts(ctx, run.ID)
		if e != nil || len(attempts) != 1 {
			t.Fatal("extra writer", e)
		}
		return
	}
	if err != nil || next.Attempt.RunID != run.ID || next.Attempt.ID == start.Attempt.ID {
		t.Fatalf("resume did not create next attempt: %+v %v", next, err)
	}
}

// T03: uncertain spawn holds authority; it must not be made retryable by a restart.
func TestUnknownStartBlocksWorkspaceAndNewWork(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	effects, _ := store.PendingEffects(ctx, 10)
	if _, err := svc.BeginStart(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "unknown"}); err != nil {
		t.Fatal(err)
	}
	w, err := store.ReadWorkspace(ctx, "w")
	if err != nil || w.Reservation != "blocked" {
		t.Fatalf("unknown workspace free: %+v %v", w, err)
	}
	r, _ := store.ReadRun(ctx, run.ID)
	if r.WaitReason != "process_unknown" {
		t.Fatalf("unknown hidden: %+v", r)
	}
	if _, err := svc.Claim(ctx, ids[0]); err == nil {
		t.Fatal("unknown restarted")
	}
}

// T07/T19: an answer may arrive during cleanup failure, but execution must wait for recovery.
func TestAnswerDuringCleanupFailureIsRetainedUntilCollectionRecovers(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	effects, _ := store.PendingEffects(ctx, 10)
	start, err := svc.BeginStart(ctx, effects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "process"}}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.SubmitAttempt(ctx, domain.SubmitCommand{CommandID: "question", AttemptID: start.Attempt.ID, Token: start.Token, PlanRevision: run.PlanRevision, Generation: start.Attempt.Generation, Submission: domain.Submission{Kind: "needs_decision", Decision: &domain.DecisionDetails{Question: "which API", Options: []string{}, Impact: "Select the API before resuming."}, ProgressRef: "dirty", Dirty: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(ctx, start.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCollected(ctx, start.Attempt.ID, domain.CollectedResult{CleanupComplete: false, OutputRef: "log"}); err != nil {
		t.Fatal(err)
	}
	waiting, _ := store.ReadRun(ctx, run.ID)
	decision, err := store.PendingDecision(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AnswerWithinScope(ctx, decision.ID, "owner", waiting.Version, "use A"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, ids[0]); err == nil {
		t.Fatal("answer bypassed cleanup")
	}
	if err := svc.RecordCollected(ctx, start.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: "log", Dirty: true}); err != nil {
		t.Fatal(err)
	}
	next, err := svc.Claim(ctx, ids[0])
	if err != nil || next.Attempt.ID == start.Attempt.ID {
		t.Fatalf("answered decision lost after cleanup: %+v %v", next, err)
	}
}

// T02/T07: cancellation remains authoritative even when collection needs retry.
func TestCancelledCollectionFailureKeepsStoppingIntent(t *testing.T) {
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
	if err := svc.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "owned"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCollected(ctx, claim.Attempt.ID, domain.CollectedResult{}); err != nil {
		t.Fatalf("cleanup failure could not be recorded: %v", err)
	}
	r, _ := store.ReadRun(ctx, run.ID)
	if r.Status != domain.RunStopping || !r.CancelRequested || r.WaitReason != "cleanup_required" {
		t.Fatalf("cancel intent lost: %+v", r)
	}
	w, _ := store.ReadWorkspace(ctx, "w")
	if w.Reservation != "blocked" {
		t.Fatal("cleanup failure did not block workspace")
	}
	if err := svc.RecordCollected(ctx, claim.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: "cancel-log"}); err != nil {
		t.Fatal(err)
	}
	r, _ = store.ReadRun(ctx, run.ID)
	if r.Status != domain.RunStopping {
		t.Fatal("collection resurrected cancelled execution")
	}
}
