package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func channelDecision(t *testing.T) (*sqlite.Store, *kernel.Service, domain.Run, domain.Decision) {
	t.Helper()
	state, svc, run := plannedRun(t)
	run, decision := openWorkerDecision(t, state, svc, run)
	svc = testService(state, kernel.WithOperators([]string{"owner"}))
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "bind", Identity: channelScope(), ProjectID: "p", Enabled: true, Reason: "bind replies"}); err != nil {
		t.Fatal(err)
	}
	return state, svc, run, decision
}

// openWorkerDecision exercises the real claim/submission/stop/collect path.
func openWorkerDecision(t *testing.T, state *sqlite.Store, svc *kernel.Service, run domain.Run, output ...domain.ArtifactRef) (domain.Run, domain.Decision) {
	t.Helper()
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
	if err := svc.RecordStart(t.Context(), effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "channel-owned"}}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.SubmitAttempt(t.Context(), domain.SubmitCommand{CommandID: "ask", AttemptID: claim.Attempt.ID, Token: start.Token, PlanRevision: run.PlanRevision, Generation: claim.Attempt.Generation, Submission: domain.Submission{Kind: "needs_decision", Dirty: true, ProgressRef: "dirty preserved", Decision: &domain.DecisionDetails{Question: "choose API", Options: []string{"stable", "preview"}, Impact: "continue on the same Run"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(t.Context(), claim.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	outputID := "artifact:log"
	if len(output) > 0 {
		if err := svc.RegisterEvidence(t.Context(), output[0]); err != nil {
			t.Fatal(err)
		}
		outputID = output[0].ID
	}
	if err := svc.RecordCollected(t.Context(), claim.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: outputID, Dirty: true}); err != nil {
		t.Fatal(err)
	}
	run, err = state.ReadRun(t.Context(), run.ID)
	if err != nil || run.Status != domain.RunWaiting {
		t.Fatal(run, err)
	}
	decision, err := state.PendingDecision(t.Context(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return run, decision
}
func TestChannelAnswerPreservesDecisionVersionAndResumesSameRunOnce(t *testing.T) {
	state, svc, waiting, decision := channelDecision(t)
	request := domain.ChannelControlRequest{Envelope: channelRequest().Envelope, ExpectedBindingRevision: 1, Action: "answer", RunID: waiting.ID, ExpectedRunVersion: waiting.Version, DecisionID: decision.ID, Answer: "자유 답변: stable API 사용, 나머지는 보류"}
	request.Envelope.ReplyTo = "untrusted-hint-only"
	stale := request
	stale.ExpectedRunVersion--
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	other, err := svc.Submit(t.Context(), domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "other-question-target", ProjectID: "p", RepoID: "r", Text: "independent request", Goal: domain.GoalAnswer})
	if err != nil {
		t.Fatal(err)
	}
	// Distinct valid Runs can have the same version. The Decision ID must bind
	// to the requested Run, rather than passing just owner/version checks.
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		for other.Version < waiting.Version {
			if err := tx.CASRun(t.Context(), other, other.Version); err != nil {
				return err
			}
			other.Version++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wrong := request
	wrong.RunID = other.ID
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", wrong); err == nil {
		t.Fatal("reply hint substituted for target")
	}
	record, err := svc.ApplyChannelControl(t.Context(), "owner", request)
	if err != nil || record.RunID != waiting.ID || record.ResultStatus != domain.RunActive || record.ResultVersion <= waiting.Version {
		t.Fatal(record, err)
	}
	attempts, err := state.Attempts(t.Context(), waiting.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatal("answer directly started a worker", attempts, err)
	}
	replay, err := svc.ApplyChannelControl(t.Context(), "owner", request)
	if err != nil || !reflect.DeepEqual(record, replay) {
		t.Fatal(replay, err)
	}
	changed := request
	changed.Answer = "different answer"
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	newMessage := request
	newMessage.Envelope.MessageID = "late-reply"
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", newMessage); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("late reply reused prior revision", err)
	}
	// A received answer cannot also be interpreted as a new goal.
	goal := channelRequest()
	if _, err := svc.SubmitChannelGoal(t.Context(), "owner", goal); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("one message admitted both answer and goal", err)
	}
	var stored domain.Decision
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		var err error
		stored, err = tx.ReadDecision(t.Context(), decision.ID)
		return err
	}); err != nil || stored.Answer != request.Answer {
		t.Fatal(stored, err)
	}
}
func TestChannelCancelRecordsStoppingAndSharesInboxWithGoals(t *testing.T) {
	state, _, run := plannedRun(t)
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "bind", Identity: channelScope(), ProjectID: "p", Enabled: true, Reason: "bind commands"}); err != nil {
		t.Fatal(err)
	}
	goal := channelRequest()
	accepted, err := svc.SubmitChannelGoal(t.Context(), "owner", goal)
	if err != nil {
		t.Fatal(err)
	}
	request := domain.ChannelControlRequest{Envelope: goal.Envelope, ExpectedBindingRevision: 1, Action: "cancel", RunID: run.ID, ExpectedRunVersion: run.Version}
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", request); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("accepted goal became a control", err)
	}
	request.Envelope.MessageID = "cancel-message"
	record, err := svc.ApplyChannelControl(t.Context(), "owner", request)
	if err != nil || record.ResultStatus != domain.RunStopping {
		t.Fatal(record, err)
	}
	current, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !current.CancelRequested || current.Status != domain.RunStopping {
		t.Fatal(current, err)
	}
	effects, err := state.RunEffects(t.Context(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := len(effects)
	again, err := svc.ApplyChannelControl(t.Context(), "owner", request)
	if err != nil || !reflect.DeepEqual(again, record) {
		t.Fatal(again, err)
	}
	effects, err = state.RunEffects(t.Context(), run.ID)
	if err != nil || len(effects) != before {
		t.Fatal("cancel replay repeated stop", effects, err)
	}
	registerProject(t, state, "owner", "foreign-project", "foreign-repo")
	foreign, err := svc.Submit(t.Context(), domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "foreign-target", ProjectID: "foreign-project", RepoID: "foreign-repo", Text: "independent project", Goal: domain.GoalAnswer})
	if err != nil {
		t.Fatal(err)
	}
	crossProject := request
	crossProject.Envelope.MessageID = "wrong-project"
	crossProject.RunID, crossProject.ExpectedRunVersion = foreign.ID, foreign.Version
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", crossProject); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("binding controlled another project", err)
	}
	other, err := state.ReadRun(t.Context(), accepted.RunID)
	if err != nil || other.CancelRequested {
		t.Fatal("cancel affected unrelated goal", other, err)
	}
}

type rejectChannelControlStore struct{ ports.StateStore }
type rejectChannelControlTx struct{ ports.StateTx }

func (s rejectChannelControlStore) Transact(ctx context.Context, f func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return f(rejectChannelControlTx{tx}) })
}
func (t rejectChannelControlTx) InsertChannelControl(context.Context, domain.ChannelControlReceipt) error {
	return errors.New("control receipt unavailable")
}
func TestChannelControlReceiptFailureRollsBackAnswerAndCancellation(t *testing.T) {
	for _, action := range []string{"answer", "cancel"} {
		t.Run(action, func(t *testing.T) {
			state, svc, run, decision := channelDecision(t)
			request := domain.ChannelControlRequest{Envelope: channelRequest().Envelope, ExpectedBindingRevision: 1, Action: action, RunID: run.ID, ExpectedRunVersion: run.Version}
			if action == "answer" {
				request.DecisionID, request.Answer = decision.ID, "stable"
			}
			broken := testService(rejectChannelControlStore{state}, kernel.WithOperators([]string{"owner"}))
			if r, err := broken.ApplyChannelControl(t.Context(), "owner", request); err == nil || r.RunID != "" {
				t.Fatal(r, err)
			}
			current, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(current, run) {
				t.Fatal("failed receipt changed Run", current, err)
			}
			pending, err := state.PendingDecision(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(pending, decision) {
				t.Fatal(pending, err)
			}
			if _, err := svc.ApplyChannelControl(t.Context(), "owner", request); err != nil {
				t.Fatal(err)
			}
		})
	}
}
