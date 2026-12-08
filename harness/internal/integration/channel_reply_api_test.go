package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestChannelReplyAdministrationPreservesRunAndNeverReissuesUnknown(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	newReply := func(message string, sequence int64) domain.ChannelReply {
		t.Helper()
		u := receptionUpdate()
		u.Sequence = sequence
		u.Envelope.MessageID = message
		u.Envelope.Text = "/unsupported"
		if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
			t.Fatal(err)
		}
		reply, err := svc.ReadChannelReply(t.Context(), "owner", domain.ChannelReplyID(u.Envelope.MessageKey()))
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	reply := newReply("refusal-1", 51)
	evidence, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer evidence.Close()
	sender := &fixtureReplySender{send: func(_ context.Context, r domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
		return domain.ChannelDeliveryObservation{ClaimID: r.ClaimID, Outcome: "unknown", FailureCode: "transport_error"}, nil
	}}
	driver, err := channels.NewReplyDriver(svc, sender)
	if err != nil {
		t.Fatal(err)
	}
	common := api.NewManaged(svc, func() { t.Error("reply management woke Run execution") }, api.WithAdministration(evidence, t.TempDir()), api.WithChannelReplyDispatcher(driver))
	auth, err := protocol.OperatorAuth("owner", strings.Repeat("r", 32))
	if err != nil {
		t.Fatal(err)
	}
	h, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	defer h.CloseEventStreams()
	server := httptest.NewServer(h)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, strings.Repeat("r", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	call := func(action string, request api.ChannelReplyRequest) domain.ChannelReply {
		t.Helper()
		response, err := client.Admin(t.Context(), action, api.AdminRequest{SchemaVersion: "v2", ChannelReply: &request})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		raw, err := domain.EncodeStrict(response.Result)
		if err != nil {
			t.Fatal(err)
		}
		var result domain.ChannelReply
		if err := domain.DecodeStrict(raw, &result); err != nil || !result.Valid() {
			t.Fatal(result, err)
		}
		return result
	}
	read := call("read-channel-reply", api.ChannelReplyRequest{ReplyID: reply.ID})
	if read.Status != "pending" {
		t.Fatal(read)
	}
	unknown := call("dispatch-channel-reply", api.ChannelReplyRequest{ReplyID: reply.ID, Version: reply.Version})
	if unknown.Status != "unknown" || sender.sends.Load() != 1 {
		t.Fatal(unknown, sender.sends.Load())
	}
	for _, action := range []string{"dispatch-channel-reply", "cancel-channel-reply", "recover-channel-reply"} {
		response, err := client.Admin(t.Context(), action, api.AdminRequest{SchemaVersion: "v2", ChannelReply: &api.ChannelReplyRequest{ReplyID: reply.ID, Version: unknown.Version}})
		if err != nil || response.Error == nil || response.Error.Code != "conflict" {
			t.Fatal(action, response, err)
		}
	}
	lost := newReply("refusal-2", 52)
	claim, err := svc.BeginChannelReply(t.Context(), "owner", lost.ID, lost.Version)
	if err != nil {
		t.Fatal(err)
	}
	recovered := call("recover-channel-reply", api.ChannelReplyRequest{ReplyID: claim.ID, Version: claim.Version})
	if recovered.Status != "unknown" || recovered.ClaimID != claim.ClaimID || recovered.Observation.FailureCode != "interrupted" {
		t.Fatal(recovered)
	}
	cancelled := newReply("refusal-3", 53)
	cancelled = call("cancel-channel-reply", api.ChannelReplyRequest{ReplyID: cancelled.ID, Version: cancelled.Version})
	if cancelled.Status != "cancelled" {
		t.Fatal(cancelled)
	}
	response, err := client.Admin(t.Context(), "channel-reply-history", api.AdminRequest{SchemaVersion: "v2", ChannelReply: &api.ChannelReplyRequest{ReplyID: recovered.ID}})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var history []domain.ChannelReply
	if err := domain.DecodeStrict(raw, &history); err != nil || len(history) != 3 || history[1].Status != "sending" || history[2].Status != "unknown" {
		t.Fatal(history, err)
	}
	request := api.AdminRequest{SchemaVersion: "v2", ChannelReply: &api.ChannelReplyRequest{ReplyID: reply.ID}}
	if _, err := common.Admin(t.Context(), "read-channel-reply", request, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("worker read reply", err)
	}
	if _, err := common.Admin(t.Context(), "read-channel-reply", request, api.Principal{Actor: "other"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign owner read reply", err)
	}
	request.ChannelReply.Version = 1
	if _, err := common.Admin(t.Context(), "read-channel-reply", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed read/mutation fields", err)
	}
	request.ChannelReply.Version = 0
	request.ChannelDelivery = &api.ChannelDeliveryRequest{DeliveryID: "unrelated"}
	if _, err := common.Admin(t.Context(), "read-channel-reply", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed admin payload", err)
	}
	unconfigured := api.NewManaged(svc, nil, api.WithAdministration(evidence, t.TempDir()))
	if _, err := unconfigured.Admin(t.Context(), "dispatch-channel-reply", api.AdminRequest{SchemaVersion: "v2", ChannelReply: &api.ChannelReplyRequest{ReplyID: reply.ID, Version: reply.Version}}, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("unconfigured dispatcher reported success", err)
	}
	after, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(after, run) || sender.sends.Load() != 1 {
		t.Fatal("reply administration changed Run or resent", after, err)
	}
}
