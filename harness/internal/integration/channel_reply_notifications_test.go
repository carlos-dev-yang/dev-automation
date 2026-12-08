package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"path/filepath"
	"testing"
)

func TestNotificationTickSharesOneSendLimitBetweenRunAndRefusal(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, _, _ := channelDeliveryRun(t, state)
	u := receptionUpdate()
	u.Envelope.MessageID = "bad-command"
	u.Envelope.Text = "/cancel missing"
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	replySender := &fixtureReplySender{send: func(_ context.Context, r domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
		return domain.ChannelDeliveryObservation{ClaimID: r.ClaimID, Outcome: "sent", ExternalMessageID: "reply-1"}, nil
	}}
	runSender := &fixtureChannelSender{send: func(_ context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
		return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "sent", ExternalMessageID: "status-1"}, nil
	}}
	replies, err := channels.NewReplyDriver(svc, replySender)
	if err != nil {
		t.Fatal(err)
	}
	deliveries, err := channels.NewDeliveryDriver(svc, runSender)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := channels.NewNotificationDriver(svc, deliveries, "owner", "bot-1", channels.WithReplyNotifications(svc, replies))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for expected := int32(1); expected <= 2; expected++ {
		result, err := driver.Tick(t.Context())
		if err != nil || result.Outcome != "sent" || seen[result.DeliveryID] || runSender.sends.Load()+replySender.sends.Load() != expected {
			t.Fatal("per-tick shared limit or identity broken", result, err)
		}
		seen[result.DeliveryID] = true
	}
	if runSender.sends.Load() != 1 || replySender.sends.Load() != 1 {
		t.Fatal("one kind starved the other")
	}
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	result, err := driver.Tick(t.Context())
	if err != nil || result.DeliveryID != "" || replySender.sends.Load() != 1 {
		t.Fatal("replayed rejection resent", result, err)
	}
}

func TestPendingRefusalIsRetiredWhenBindingIsDisabled(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, _, _ := channelDeliveryRun(t, state)
	u := receptionUpdate()
	u.Envelope.MessageID = "bad"
	u.Envelope.Text = "/unsupported"
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "disable", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 1, Reason: "stop replies"}); err != nil {
		t.Fatal(err)
	}
	pending, err := svc.CollectChannelReplies(t.Context(), "owner", "bot-1")
	if err != nil || len(pending) != 0 {
		t.Fatal(pending, err)
	}
	reply, err := svc.ReadChannelReply(t.Context(), "owner", domain.ChannelReplyID(u.Envelope.MessageKey()))
	if err != nil || reply.Status != "cancelled" {
		t.Fatal("revoked pending reply remained sendable", reply, err)
	}
}
