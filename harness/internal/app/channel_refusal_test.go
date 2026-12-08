//go:build darwin

package app

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

func TestDaemonChannelRejectionProducesOneReplyWithoutRun(t *testing.T) {
	c := pollingConfig(t)
	c.ChannelProvider.NotifyEnabled = true
	var received, replies atomic.Int32
	replied := make(chan struct{})
	var svc *kernel.Service
	var scope domain.ChannelIdentity
	p := &channelProviderFixture{
		receive: func(ctx context.Context, offset int64) ([]domain.ChannelUpdate, error) {
			if received.Add(1) > 1 {
				if offset != 43 {
					t.Error("receipt was not acknowledged", offset)
				}
				<-ctx.Done()
				return nil, ctx.Err()
			}
			now := time.Now().UnixMilli()
			e := domain.InboundEnvelope{Identity: scope, MessageID: "5", Text: "/cancel missing", Payload: `{"fixture":true}`, ReceivedAt: now}
			return []domain.ChannelUpdate{{Channel: "telegram", AccountID: "123", Sequence: 42, Payload: e.Payload, ReceivedAt: now, Envelope: &e}}, nil
		},
		reply: func(ctx context.Context, claim domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
			stored, err := svc.ReadChannelReply(ctx, "owner", claim.ID)
			if err != nil || stored.Status != "sending" || stored.ClaimID != claim.ClaimID || stored.Reason != "invalid_command" {
				t.Error("reply detached from actual refusal", stored, err)
			}
			if replies.Add(1) == 1 {
				close(replied)
			}
			return domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "sent", ExternalMessageID: "99"}, nil
		},
	}
	r, err := openRuntimeWithChannelFactory(t.Context(), c, io.Discard, func(string, string) (channelProvider, error) { return p, nil })
	if err != nil {
		t.Fatal(err)
	}
	svc, scope = registerDaemonChannel(t, r)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.serve(ctx, nil) }()
	select {
	case <-replied:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		cancel()
		<-done
		t.Fatal("durable refusal never reached reply sender")
	}
	ids, err := r.store.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(ids) != 0 {
		t.Fatal("refusal created execution work", ids, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("channel lifetimes did not join")
	}
	if !p.closed || replies.Load() != 1 {
		t.Fatal("reply duplicated/provider leaked", replies.Load(), p.closed)
	}
}
