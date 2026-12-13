package integration_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type fixtureChannelReceiver struct {
	receive func(context.Context, int64) ([]domain.ChannelUpdate, error)
}

func (r fixtureChannelReceiver) Receive(ctx context.Context, offset int64) ([]domain.ChannelUpdate, error) {
	return r.receive(ctx, offset)
}

type failReceptionAfterAdmission struct {
	ports.ChannelReceptionAuthority
	records atomic.Int32
}

func (f *failReceptionAfterAdmission) RecordChannelReception(ctx context.Context, actor string, u domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error) {
	if f.records.Add(1) == 2 {
		return domain.ChannelReceptionReceipt{}, domain.ErrEvidenceUnavailable
	}
	return f.ChannelReceptionAuthority.RecordChannelReception(ctx, actor, u)
}

func TestChannelPollRecoversAdmissionBeforeReceiptFailureWithoutSecondRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	bindChannel(t, svc, channelScope())
	u := receptionUpdate()
	u.Envelope.Text = "/ask 원문을 설명해줘"
	unsupported := domain.ChannelUpdate{Channel: u.Channel, AccountID: u.AccountID, Sequence: 42, Payload: `{"update_id":42,"edited_message":{}}`, ReceivedAt: u.ReceivedAt, RejectionCode: "unsupported_update"}
	var polls, wakes atomic.Int32
	receiver := fixtureChannelReceiver{receive: func(_ context.Context, offset int64) ([]domain.ChannelUpdate, error) {
		polls.Add(1)
		if offset != 0 {
			t.Error("unrecorded batch was acknowledged", offset)
		}
		return []domain.ChannelUpdate{u, unsupported}, nil
	}}
	broken := &failReceptionAfterAdmission{ChannelReceptionAuthority: svc}
	driver, err := channels.NewReceptionDriver(broken, receiver, "owner", u.AccountID, func() { wakes.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Poll(t.Context()); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("receipt failure hidden", err)
	}
	ids, err := state.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(ids) != 1 || wakes.Load() != 1 {
		t.Fatal("admission missing or duplicated", ids, err, wakes.Load())
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithOperators([]string{"owner"}))
	driver, err = channels.NewReceptionDriver(svc, receiver, "owner", u.AccountID, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := driver.Poll(t.Context())
	if err != nil || result.Cursor.NextOffset != 43 || result.Accepted != 1 || result.Rejected != 1 || result.Received != 2 || polls.Load() != 2 {
		t.Fatal(result, err)
	}
	after, err := state.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(after) != 1 || after[0] != ids[0] {
		t.Fatal("replay allocated second Run", after, err)
	}
	run, err := state.ReadRun(t.Context(), ids[0])
	if err != nil || run.Request.Text != u.Envelope.Text || run.Request.Payload != u.Payload || run.Request.Goal != domain.GoalAnswer {
		t.Fatal("source or goal changed", run, err)
	}
}

func TestChannelPollRefusesStaleTargetThenAppliesExactCancel(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	u := receptionUpdate()
	u.Envelope.MessageID = "stale"
	u.Envelope.Text = fmt.Sprintf("/cancel %s %d", run.ID, run.Version+1)
	valid := u
	e := *u.Envelope
	e.MessageID = "cancel-now"
	e.Text = fmt.Sprintf("/cancel %s %d", run.ID, run.Version)
	valid.Envelope = &e
	valid.Sequence++
	driver, err := channels.NewReceptionDriver(svc, fixtureChannelReceiver{receive: func(context.Context, int64) ([]domain.ChannelUpdate, error) {
		return []domain.ChannelUpdate{u, valid}, nil
	}}, "owner", u.AccountID, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := driver.Poll(t.Context())
	if err != nil || result.Rejected != 1 || result.Accepted != 1 || result.Cursor.NextOffset != valid.Sequence+1 {
		t.Fatal(result, err)
	}
	current, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || current.Status != domain.RunStopping || !current.CancelRequested || current.Version != run.Version+1 {
		t.Fatal("cancel bypassed stopping or executed twice", current, err)
	}
	r, err := svc.RecordChannelReception(t.Context(), "owner", u)
	if err != nil || r.Reason != "stale_target" {
		t.Fatal(r, err)
	}
}

func TestChannelPollDoesNotOverlapOrPartiallyConsumeInvalidBatch(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	entered, release := make(chan struct{}), make(chan struct{})
	driver, err := channels.NewReceptionDriver(svc, fixtureChannelReceiver{receive: func(ctx context.Context, _ int64) ([]domain.ChannelUpdate, error) {
		close(entered)
		select {
		case <-release:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}, "owner", "bot-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := driver.Poll(t.Context()); done <- err }()
	<-entered
	_, overlap := driver.Poll(t.Context())
	close(release)
	if err := <-done; err != nil || !errors.Is(overlap, domain.ErrConflict) {
		t.Fatal(err, overlap)
	}
	u := receptionUpdate()
	foreign := u
	foreign.AccountID = "other-bot"
	driver, err = channels.NewReceptionDriver(svc, fixtureChannelReceiver{receive: func(context.Context, int64) ([]domain.ChannelUpdate, error) {
		return []domain.ChannelUpdate{u, foreign}, nil
	}}, "owner", "bot-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Poll(t.Context()); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("foreign/incomplete batch accepted", err)
	}
	cursor, err := svc.ReadChannelCursor(t.Context(), "owner", "bot-1")
	if err != nil || cursor.Version != 0 {
		t.Fatal("invalid batch partially persisted", cursor, err)
	}
}

func TestChannelPollAnswersOnlyExactDecisionAndKeepsOneAttempt(t *testing.T) {
	state, svc, waiting, decision := channelDecision(t)
	u := receptionUpdate()
	u.Envelope.MessageID = "unknown-question"
	u.Envelope.ReplyTo = "untrusted-reply-hint"
	u.Envelope.Text = fmt.Sprintf("/answer %s %d missing-question 답변", waiting.ID, waiting.Version)
	answer := u
	e := *u.Envelope
	e.MessageID = "exact-answer"
	e.Text = fmt.Sprintf("/answer %s %d %s stable 사용\n나머지는 보류", waiting.ID, waiting.Version, decision.ID)
	answer.Envelope = &e
	answer.Sequence++
	driver, err := channels.NewReceptionDriver(svc, fixtureChannelReceiver{receive: func(context.Context, int64) ([]domain.ChannelUpdate, error) {
		return []domain.ChannelUpdate{u, answer}, nil
	}}, "owner", u.AccountID, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := driver.Poll(t.Context())
	if err != nil || result.Accepted != 1 || result.Rejected != 1 {
		t.Fatal(result, err)
	}
	r, err := svc.RecordChannelReception(t.Context(), "owner", u)
	if err != nil || r.Reason != "target_unavailable" {
		t.Fatal("reply hint substituted target", r, err)
	}
	current, err := state.ReadRun(t.Context(), waiting.ID)
	if err != nil || current.Status != domain.RunActive {
		t.Fatal(current, err)
	}
	attempts, err := state.Attempts(t.Context(), waiting.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatal("gateway started a worker", attempts, err)
	}
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		d, err := tx.ReadDecision(t.Context(), decision.ID)
		if err != nil {
			return err
		}
		if d.Status != "answered" || d.Answer != "stable 사용\n나머지는 보류" {
			t.Fatal(d)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNaturalQuestionAndConfirmedWorkUseSameChannelIntake(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	host := &chatFixture{action: "read"}
	svc, _ := chatService(t, state, host)
	bindChannel(t, svc, channelScope())
	first := receptionUpdate()
	first.Envelope.Text = "현재 구조를 설명해줘"
	first.Envelope.ReplyTo = ""
	second := first
	e := *first.Envelope
	e.MessageID = "work-message"
	e.Text = "/work lean src/main.go 간단한 오류 수정"
	second.Envelope = &e
	second.Sequence++
	driver, err := channels.NewReceptionDriver(svc, fixtureChannelReceiver{receive: func(context.Context, int64) ([]domain.ChannelUpdate, error) {
		return []domain.ChannelUpdate{first, second}, nil
	}}, "owner", first.AccountID, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := driver.Poll(t.Context())
	if err != nil || result.Accepted != 2 || host.calls != 1 {
		t.Fatal(result, err)
	}
	for _, update := range []domain.ChannelUpdate{first, second} {
		receipt, err := svc.RecordChannelReception(t.Context(), "owner", update)
		if err != nil {
			t.Fatal(err)
		}
		_ = receipt
	}
	ids, err := state.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	goals := map[domain.CompletionGoal]bool{}
	for _, id := range ids {
		run, err := state.ReadRun(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		goals[run.Request.Goal] = true
		if run.Request.Routing == nil || run.Request.Routing.Grade != "lean" || run.Request.Payload != first.Payload {
			t.Fatal("lost source/profile", run)
		}
		if run.Request.Goal == domain.GoalValidated && !run.Request.Routing.RiskReviewed {
			t.Fatal("explicit work not confirmed")
		}
	}
	if !goals[domain.GoalAnswer] || !goals[domain.GoalValidated] {
		t.Fatal(goals)
	}
	proposal, err := svc.ProposeGoal(t.Context(), "owner", "project", "무엇을 바꿔야 하지?")
	if err != nil || !proposal.NeedsConfirmation || proposal.Routing.RiskReviewed {
		t.Fatal(proposal, err)
	}
	after, err := state.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(after) != 2 {
		t.Fatal("proposal allocated execution", after, err)
	}
}
