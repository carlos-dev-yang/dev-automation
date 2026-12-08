package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func receptionUpdate() domain.ChannelUpdate {
	e := channelRequest().Envelope
	return domain.ChannelUpdate{Channel: e.Identity.Channel, AccountID: e.Identity.AccountID, Sequence: 41, Payload: e.Payload, Envelope: &e, ReceivedAt: e.ReceivedAt}
}

func TestChannelCursorRequiresEveryDurableReceiptAndSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner", "other"}))
	bindChannel(t, svc, channelScope())
	u := receptionUpdate()
	if _, err := svc.RecordChannelReception(t.Context(), "owner", u); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unadmitted input marked accepted", err)
	}
	request := channelRequest()
	request.Envelope = *u.Envelope
	intake, err := svc.SubmitChannelGoal(t.Context(), "owner", request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "disable", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 1, Reason: "stop future admission"}); err != nil {
		t.Fatal(err)
	}
	receipt, err := svc.RecordChannelReception(t.Context(), "owner", u)
	if err != nil || receipt.RunID != intake.RunID || receipt.Disposition != "accepted" {
		t.Fatal(receipt, err)
	}
	rejected := domain.ChannelUpdate{Channel: u.Channel, AccountID: u.AccountID, Sequence: 45, Payload: `{"update_id":45,"edited_message":{}}`, ReceivedAt: u.ReceivedAt, RejectionCode: "unsupported_update"}
	batch := []domain.ChannelUpdate{u, rejected}
	cursor, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil || cursor.NextOffset != 0 {
		t.Fatal(cursor, err)
	}
	if _, err := svc.AdvanceChannelCursor(t.Context(), "owner", cursor, 0, batch); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("partial receipt skipped update", err)
	}
	if _, err := svc.RecordChannelReception(t.Context(), "owner", rejected); err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			_, err := svc.AdvanceChannelCursor(t.Context(), "owner", cursor, 0, batch)
			if err == nil {
				wins.Add(1)
			} else if !errors.Is(err, domain.ErrConflict) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("cursor advanced more than once", wins.Load())
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithOperators([]string{"owner", "other"}))
	current, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil || current.NextOffset != 46 || current.Version != cursor.Version+1 {
		t.Fatal(current, err)
	}
	if _, err := svc.ReadChannelCursor(t.Context(), "other", u.AccountID); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign cursor disclosed", err)
	}
	replayEnvelope := *u.Envelope
	u.Envelope = &replayEnvelope
	u.ReceivedAt++
	u.Envelope.ReceivedAt++
	again, err := svc.RecordChannelReception(t.Context(), "owner", u)
	if err != nil || !reflect.DeepEqual(again, receipt) {
		t.Fatal("restart replaced receipt", again, err)
	}
	u.Payload = `{"changed":true}`
	u.Envelope.Payload = u.Payload
	if _, err := svc.RecordChannelReception(t.Context(), "owner", u); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("changed source overwrote receipt", err)
	}
	events, err := state.Events(t.Context(), intake.RunID, 0)
	if err != nil || len(events) != 2 {
		t.Fatal("reception created execution events", events, err)
	}
}

func TestChannelReceptionLinksActualControlWithoutReapplyingIt(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	u := receptionUpdate()
	u.Sequence = 60
	u.Envelope.MessageID = "control-60"
	u.Envelope.Text = "/cancel exact-run"
	control, err := svc.ApplyChannelControl(t.Context(), "owner", domain.ChannelControlRequest{Envelope: *u.Envelope, ExpectedBindingRevision: 1, Action: "cancel", RunID: run.ID, ExpectedRunVersion: run.Version})
	if err != nil {
		t.Fatal(err)
	}
	r, err := svc.RecordChannelReception(t.Context(), "owner", u)
	if err != nil || r.RunID != control.RunID || r.MessageKey != u.Envelope.MessageKey() {
		t.Fatal(r, err)
	}
	current, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || current.Version != control.ResultVersion || current.Status != control.ResultStatus {
		t.Fatal("recording transport reapplied control", current, err)
	}
	wrong := *u.Envelope
	wrong.Text = "different command"
	u.Envelope = &wrong
	u.Sequence++
	if _, err := svc.RecordChannelReception(t.Context(), "owner", u); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unmatched source linked accepted control", err)
	}
}

type rejectReceptionStore struct {
	ports.StateStore
	cursor bool
}
type rejectReceptionTx struct {
	ports.StateTx
	cursor bool
}

func (s rejectReceptionStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectReceptionTx{tx, s.cursor}) })
}
func (t rejectReceptionTx) InsertChannelReception(ctx context.Context, r domain.ChannelReceptionReceipt) error {
	if !t.cursor {
		return domain.ErrEvidenceUnavailable
	}
	return t.StateTx.InsertChannelReception(ctx, r)
}
func (t rejectReceptionTx) CASChannelCursor(ctx context.Context, c domain.ChannelCursor, expected int64) error {
	if t.cursor {
		return domain.ErrEvidenceUnavailable
	}
	return t.StateTx.CASChannelCursor(ctx, c, expected)
}

func TestChannelReceiptAndCursorFailuresKeepUnacknowledgedSource(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	u := domain.ChannelUpdate{Channel: "telegram", AccountID: "bot-1", Sequence: 100, Payload: `{"update_id":100}`, ReceivedAt: time.Now().UnixMilli(), RejectionCode: "unsupported_update"}
	bad := testService(rejectReceptionStore{StateStore: state}, kernel.WithOperators([]string{"owner"}))
	if _, err := bad.RecordChannelReception(t.Context(), "owner", u); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	c, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil || c.Version != 0 || c.NextOffset != 0 {
		t.Fatal("receipt failure left partial cursor", c, err)
	}
	if _, err := svc.RecordChannelReception(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	c, err = svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	bad = testService(rejectReceptionStore{StateStore: state, cursor: true}, kernel.WithOperators([]string{"owner"}))
	if _, err := bad.AdvanceChannelCursor(t.Context(), "owner", c, 0, []domain.ChannelUpdate{u}); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	unchanged, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil || !reflect.DeepEqual(unchanged, c) {
		t.Fatal("failed cursor write acknowledged input", unchanged, err)
	}
	advanced, err := svc.AdvanceChannelCursor(t.Context(), "owner", c, 0, []domain.ChannelUpdate{u})
	if err != nil || advanced.NextOffset != 101 {
		t.Fatal(advanced, err)
	}
	if _, err := svc.AdvanceChannelCursor(t.Context(), "owner", advanced, 0, []domain.ChannelUpdate{u}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("early cursor reset", err)
	}
	later := time.UnixMilli(advanced.LastUpdateAt).Add(8 * 24 * time.Hour)
	svc = testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithClock(func() time.Time { return later }))
	if advanced.PollOffset(later.UnixMilli()) != 0 {
		t.Fatal("idle random ID recovery not available")
	}
	u.Sequence = 7
	u.Payload = `{"update_id":7}`
	u.ReceivedAt = later.UnixMilli()
	if _, err := svc.RecordChannelReception(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	reset, err := svc.AdvanceChannelCursor(t.Context(), "owner", advanced, 0, []domain.ChannelUpdate{u})
	if err != nil || reset.NextOffset != 8 {
		t.Fatal("durable long-idle recovery failed", reset, err)
	}
}
