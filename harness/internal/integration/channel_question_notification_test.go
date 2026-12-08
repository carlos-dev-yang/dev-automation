package integration_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestQuestionNotificationSurvivesLaterWaitEventAndAnswerResumesSameRun(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		return tx.InsertWorkspace(t.Context(), domain.Workspace{CreatedForRunID: run.ID, ID: "question-workspace", ProjectID: "project", RepoID: "repo", Path: filepath.Join(t.TempDir(), "worktree"), Mode: "run_worktree", Lifecycle: "active", Reservation: "free"})
	}); err != nil {
		t.Fatal(err)
	}
	plan := domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "sha256:contract", InputRef: "snapshot:approved", BudgetCalls: 5, GateReserve: 2, Steps: []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "question-workspace", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}}}
	run, err = svc.SetPlan(t.Context(), run.ID, "owner", run.Version, plan)
	if err != nil {
		t.Fatal(err)
	}
	run, decision := openWorkerDecision(t, state, svc, run)
	result, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(result.Prepared) != 1 {
		t.Fatal(result, err)
	}
	delivery, err := svc.ReadChannelDelivery(t.Context(), "owner", result.Prepared[0])
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Notice.Event.Kind != "run.waiting" || delivery.Notice.DecisionID != decision.ID || delivery.Notice.Question == nil || delivery.Notice.Question.Question != decision.Details.Question || !reflect.DeepEqual(delivery.Notice.Question.Options, decision.Details.Options) || delivery.Notice.RunVersion != run.Version {
		t.Fatal("later wait event hid the actionable question", delivery.Notice)
	}
	request := domain.ChannelControlRequest{Envelope: channelRequest().Envelope, ExpectedBindingRevision: 1, Action: "answer", RunID: run.ID, ExpectedRunVersion: delivery.Notice.RunVersion, DecisionID: delivery.Notice.DecisionID, Answer: "stable API로 진행"}
	request.Envelope.MessageID = "question-answer"
	answered, err := svc.ApplyChannelControl(t.Context(), "owner", request)
	if err != nil || answered.RunID != run.ID || answered.ResultStatus != domain.RunActive {
		t.Fatal(answered, err)
	}
	result, err = svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(result.Prepared) != 1 {
		t.Fatal("answer did not replace pending question", result, err)
	}
	current, err := svc.ReadChannelDelivery(t.Context(), "owner", result.Prepared[0])
	if err != nil || current.Notice.Question != nil || current.Notice.DecisionID != "" || current.Notice.RunStatus != domain.RunActive {
		t.Fatal("answered question remained actionable", current, err)
	}
	old, err := svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
	if err != nil || old.Status != "cancelled" {
		t.Fatal("obsolete pending question remained sendable", old, err)
	}
	attempts, err := state.Attempts(t.Context(), run.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatal("channel answer allocated a worker", attempts, err)
	}
}
