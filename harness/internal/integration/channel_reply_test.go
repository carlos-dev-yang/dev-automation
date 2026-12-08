package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path/filepath"
	"sync"
	"testing"
)

func TestChannelRejectionReplyKeepsNoRunAndSingleClaimAcrossRestart(t *testing.T) {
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
	u.Envelope.Text = "/cancel missing"
	receipt, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u)
	if err != nil || receipt.Reason != "invalid_command" {
		t.Fatal(receipt, err)
	}
	id := domain.ChannelReplyID(u.Envelope.MessageKey())
	reply, err := svc.ReadChannelReply(t.Context(), "owner", id)
	if err != nil || reply.Status != "pending" || reply.Reason != receipt.Reason || reply.UpdateHash != receipt.UpdateHash || reply.SourceMessageKey != receipt.SourceMessageKey() {
		t.Fatal(reply, err)
	}
	if _, err := svc.ReadChannelReply(t.Context(), "other", id); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign reply read", err)
	}
	var wg sync.WaitGroup
	claims := make(chan domain.ChannelReply, 6)
	for range 6 {
		wg.Go(func() {
			claim, err := svc.BeginChannelReply(t.Context(), "owner", id, reply.Version)
			if err == nil {
				claims <- claim
			} else if !errors.Is(err, domain.ErrConflict) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	close(claims)
	var claim domain.ChannelReply
	count := 0
	for c := range claims {
		claim = c
		count++
	}
	if count != 1 {
		t.Fatal("multiple reply rights", count)
	}
	unknown, err := svc.RecordChannelReply(t.Context(), "owner", id, domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "unknown", FailureCode: "transport_error"})
	if err != nil || unknown.Status != "unknown" {
		t.Fatal(unknown, err)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithOperators([]string{"owner"}))
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginChannelReply(t.Context(), "owner", id, unknown.Version); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unknown reply reissued", err)
	}
	late, err := svc.RecordChannelReply(t.Context(), "owner", id, domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "sent", ExternalMessageID: "denial-1"})
	if err != nil || late.Status != "sent" {
		t.Fatal(late, err)
	}
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		history, err := tx.ChannelReplyHistory(t.Context(), id)
		if err == nil && (len(history) != 4 || history[2].Status != "unknown") {
			t.Error("unknown evidence lost", history)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ids, err := state.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(ids) != 0 {
		t.Fatal("refusal invented a Run", ids, err)
	}
}

type rejectReplyStore struct{ ports.StateStore }
type rejectReplyTx struct{ ports.StateTx }

func (s rejectReplyStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectReplyTx{tx}) })
}
func (rejectReplyTx) InsertChannelReply(context.Context, domain.ChannelReply) error {
	return domain.ErrEvidenceUnavailable
}

func TestChannelReplyWriteFailureRollsBackReceptionAndBindingRevocationBlocksSend(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	bindChannel(t, svc, channelScope())
	u := receptionUpdate()
	u.Envelope.Text = "/unsupported"
	broken := testService(rejectReplyStore{state}, kernel.WithOperators([]string{"owner"}))
	if _, err := broken.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		_, err := tx.ReadChannelReception(t.Context(), u.AccountID, u.Sequence)
		return err
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("failed reply left acknowledgeable receipt", err)
	}
	cursor, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil || cursor.Version != 0 {
		t.Fatal("failed reply consumed cursor", cursor, err)
	}
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	reply, err := svc.ReadChannelReply(t.Context(), "owner", domain.ChannelReplyID(u.Envelope.MessageKey()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "disable", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 1, Reason: "stop replies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginChannelReply(t.Context(), "owner", reply.ID, reply.Version); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("revoked reply sent", err)
	}
}

func TestUnregisteredRejectionCannotGainReplyByLaterBinding(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	u := receptionUpdate()
	u.Envelope.Text = "/unsupported"
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	bindChannel(t, svc, channelScope())
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReadChannelReply(t.Context(), "owner", domain.ChannelReplyID(u.Envelope.MessageKey())); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("binding resurrected refused outbound route", err)
	}
}
