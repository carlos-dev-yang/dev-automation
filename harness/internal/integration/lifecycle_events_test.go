package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func requireEventCount(t *testing.T, state *sqlite.Store, id domain.RunID, kind, entity string, count int) {
	t.Helper()
	events, err := state.Events(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for _, event := range events {
		if event.Kind == kind {
			got++
			if entity != "" && event.EntityID != entity {
				t.Fatal("event points to wrong entity", event)
			}
		}
	}
	if got != count {
		t.Fatalf("%s events=%d, want %d", kind, got, count)
	}
}

func TestDecisionLifecycleEventsFollowDirectAndCollectedReportsWithoutReplay(t *testing.T) {
	for _, observed := range []bool{false, true} {
		t.Run(map[bool]string{false: "managed-submit", true: "collected-report"}[observed], func(t *testing.T) {
			state, svc, run := plannedRun(t)
			steps, err := state.FindActionCandidates(t.Context(), 10)
			if err != nil {
				t.Fatal(err)
			}
			claim, err := svc.Claim(t.Context(), steps[0])
			if err != nil {
				t.Fatal(err)
			}
			effects, err := state.PendingEffects(t.Context(), 10)
			if err != nil {
				t.Fatal(err)
			}
			start, err := svc.BeginStart(t.Context(), effects[0].ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.RecordStart(t.Context(), effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "events-process"}}); err != nil {
				t.Fatal(err)
			}
			submission := domain.Submission{Kind: "needs_decision", ReportRef: "report:question", Dirty: true, ProgressRef: "retained work", Decision: &domain.DecisionDetails{Question: "choose API", Options: []string{}, Impact: "execution stays paused"}}
			result := domain.CollectedResult{CleanupComplete: true, OutputRef: submission.ReportRef, Dirty: true}
			if observed {
				result.ObservedSubmission = &submission
			} else {
				command := domain.SubmitCommand{CommandID: "ask", AttemptID: claim.Attempt.ID, Token: start.Token, PlanRevision: run.PlanRevision, Generation: claim.Attempt.Generation, Submission: submission}
				broken := testService(rejectLifecycleEventStore{state, "decision.opened"})
				if _, err := broken.SubmitAttempt(t.Context(), command); !errors.Is(err, domain.ErrEvidenceUnavailable) {
					t.Fatal("question/event not atomic", err)
				}
				if _, err := state.PendingDecision(t.Context(), run.ID); !errors.Is(err, domain.ErrNotFound) {
					t.Fatal("question survived failed event", err)
				}
				for range 2 {
					if _, err := svc.SubmitAttempt(t.Context(), command); err != nil {
						t.Fatal(err)
					}
				}
				requireEventCount(t, state, run.ID, "decision.opened", "", 1)
				requireEventCount(t, state, run.ID, "run.waiting", "", 0)
			}
			if err := svc.RecordStopped(t.Context(), claim.Attempt.ID); err != nil {
				t.Fatal(err)
			}
			beforeAttempts, err := state.Attempts(t.Context(), run.ID)
			if err != nil {
				t.Fatal(err)
			}
			beforeBudget, err := state.ReadBudget(t.Context(), run.ID)
			if err != nil {
				t.Fatal(err)
			}
			broken := testService(rejectLifecycleEventStore{state, "attempt.collected"})
			if err := broken.RecordCollected(t.Context(), claim.Attempt.ID, result); !errors.Is(err, domain.ErrEvidenceUnavailable) {
				t.Fatal("collection/event not atomic", err)
			}
			afterAttempts, err := state.Attempts(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(beforeAttempts, afterAttempts) {
				t.Fatal("collection survived failed event", afterAttempts, err)
			}
			afterBudget, err := state.ReadBudget(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(beforeBudget, afterBudget) {
				t.Fatal("settlement survived failed event", afterBudget, err)
			}
			for range 2 {
				if err := svc.RecordCollected(t.Context(), claim.Attempt.ID, result); err != nil {
					t.Fatal(err)
				}
			}
			waiting, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "decision" {
				t.Fatal(waiting, err)
			}
			decision, err := state.PendingDecision(t.Context(), run.ID)
			if err != nil {
				t.Fatal(err)
			}
			requireEventCount(t, state, run.ID, "decision.opened", decision.ID, 1)
			requireEventCount(t, state, run.ID, "run.waiting", string(claim.Attempt.ID), 1)
			requireEventCount(t, state, run.ID, "attempt.collected", string(claim.Attempt.ID), 1)
			for range 2 {
				current, err := state.ReadRun(t.Context(), run.ID)
				if err != nil {
					t.Fatal(err)
				}
				if err := svc.AnswerDecision(t.Context(), decision.ID, "owner", current.Version, "use stable API"); err != nil {
					t.Fatal(err)
				}
			}
			requireEventCount(t, state, run.ID, "decision.answered", decision.ID, 1)
			for range 2 {
				if err := svc.Cancel(t.Context(), run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
			}
			requireEventCount(t, state, run.ID, "run.cancel_requested", string(run.ID), 1)
			current, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || current.Status != domain.RunStopping {
				t.Fatal(current, err)
			}
			attempts, err := state.Attempts(t.Context(), run.ID)
			if err != nil || len(attempts) != 1 {
				t.Fatal("events allocated work", attempts, err)
			}
		})
	}
}

type rejectLifecycleEventStore struct {
	ports.StateStore
	kind string
}
type rejectLifecycleEventTx struct {
	ports.StateTx
	kind string
}

func (s rejectLifecycleEventStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectLifecycleEventTx{tx, s.kind}) })
}
func (tx rejectLifecycleEventTx) AppendEvent(ctx context.Context, e domain.Event) error {
	if e.Kind == tx.kind {
		return domain.ErrEvidenceUnavailable
	}
	return tx.StateTx.AppendEvent(ctx, e)
}

func TestLifecycleEventFailureRollsBackAnswerAndCancellation(t *testing.T) {
	state, _, run, decision := channelDecision(t)
	for _, kind := range []string{"decision.answered", "run.cancel_requested"} {
		t.Run(kind, func(t *testing.T) {
			svc := testService(rejectLifecycleEventStore{state, kind})
			beforeEffects, err := state.RunEffects(t.Context(), run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "decision.answered" {
				err = svc.AnswerDecision(t.Context(), decision.ID, "owner", run.Version, "do not lose the question")
			} else {
				err = svc.Cancel(t.Context(), run.ID, "owner")
			}
			if !errors.Is(err, domain.ErrEvidenceUnavailable) {
				t.Fatal("event write not part of transition", err)
			}
			current, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(current, run) {
				t.Fatal(current, err)
			}
			open, err := state.PendingDecision(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(open, decision) {
				t.Fatal(open, err)
			}
			afterEffects, err := state.RunEffects(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(beforeEffects, afterEffects) {
				t.Fatal("stop side effect survived rollback", afterEffects, err)
			}
			requireEventCount(t, state, run.ID, kind, "", 0)
		})
	}
}
