package integration_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// TC-09: one channel-origin Run crosses question delivery, exact answer,
// independent validation and final delivery. Provider/executor are fixtures;
// receipts, authority, state transitions and evidence use the real kernel.
func TestChannelJourneyQuestionAnswerValidationAndResult(t *testing.T) {
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs))
	bindChannel(t, svc, channelScope())
	request := channelRequest()
	request.Goal = domain.GoalValidated
	accepted, err := svc.SubmitChannelGoal(ctx, "owner", request)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := svc.SubmitChannelGoal(ctx, "owner", request)
	if err != nil || duplicate.RunID != accepted.RunID {
		t.Fatal("duplicate admission", duplicate, err)
	}
	run, err := state.ReadRun(ctx, accepted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		return tx.InsertWorkspace(ctx, domain.Workspace{ID: "journey", CreatedForRunID: run.ID, ProjectID: "project", RepoID: "repo", Path: t.TempDir(), Mode: "run_worktree", Lifecycle: "active", Reservation: "free"})
	}); err != nil {
		t.Fatal(err)
	}
	run, err = svc.SetPlan(ctx, run.ID, "owner", run.Version, domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "sha256:contract", InputRef: "snapshot:approved", BudgetCalls: 5, GateReserve: 2, Steps: []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "journey", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}}})
	if err != nil {
		t.Fatal(err)
	}
	run, question := openWorkerDecision(t, state, svc, run, evidence(t, fs, "question execution log"))
	sender := &fixtureChannelSender{send: func(_ context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
		if d.Notice.Event.RunID != run.ID {
			t.Error("notification changed Run", d.Notice)
		}
		return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "sent", ExternalMessageID: "reply-" + d.ID}, nil
	}}
	driver, err := channels.NewDeliveryDriver(svc, sender)
	if err != nil {
		t.Fatal(err)
	}
	deliver := func(want domain.RunStatus) domain.ChannelDelivery {
		t.Helper()
		prepared, err := svc.MaterializeChannelNotifications(ctx, "owner", "bot-1")
		if err != nil || len(prepared.Prepared) != 1 {
			t.Fatal("missing notification", prepared, err)
		}
		d, err := svc.ReadChannelDelivery(ctx, "owner", prepared.Prepared[0])
		if err != nil || d.Notice.RunStatus != want {
			t.Fatal("wrong notice", d, err)
		}
		if _, err := driver.Dispatch(ctx, "owner", d.ID, d.Version); err != nil {
			t.Fatal(err)
		}
		return d
	}
	notice := deliver(domain.RunWaiting)
	if notice.Notice.DecisionID != question.ID || notice.Notice.Question == nil {
		t.Fatal("question not actionable", notice)
	}
	u := receptionUpdate()
	u.Envelope.MessageID = "answer"
	u.Envelope.Text = fmt.Sprintf("/answer-scope %s %d %s use stable", run.ID, run.Version, question.ID)
	receiver, err := channels.NewReceptionDriver(svc, fixtureChannelReceiver{receive: func(context.Context, int64) ([]domain.ChannelUpdate, error) { return []domain.ChannelUpdate{u}, nil }}, "owner", "bot-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := receiver.Poll(ctx); err != nil || result.Accepted != 1 {
		t.Fatal(result, err)
	}
	run, err = state.ReadRun(ctx, run.ID)
	if err != nil || run.Status != domain.RunActive {
		t.Fatal(run, err)
	}
	run, _ = verifyCandidateJourney(t, state, fs, svc, run)
	run, err = svc.FinishRun(ctx, run.ID)
	if err != nil || run.Status != domain.RunDone {
		t.Fatal("goal not reached", run, err)
	}
	deliver(domain.RunDone)
	if sender.sends.Load() != 2 {
		t.Fatal("wrong send count", sender.sends.Load())
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 4 {
		t.Fatal("question/worker/A-B continuity lost", attempts, err)
	}
	t.Logf("TC-09 message=%s run=%s decision=%s attempts=%d sends=%d", request.Envelope.MessageID, run.ID, question.ID, len(attempts), sender.sends.Load())
}
