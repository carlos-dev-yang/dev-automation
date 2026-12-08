package integration_test

import (
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestChannelDeliveryAPIKeepsProviderReceiptsSeparateFromRunControls(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, sequence := channelDeliveryRun(t, state)
	evidence, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer evidence.Close()
	common := api.NewManaged(svc, func() { t.Error("delivery woke Run execution") }, api.WithAdministration(evidence, t.TempDir()))
	auth, err := protocol.OperatorAuth("owner", strings.Repeat("d", 32))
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
	client, err := protocol.NewClient(server.URL, strings.Repeat("d", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	call := func(action string, request api.ChannelDeliveryRequest) domain.ChannelDelivery {
		t.Helper()
		response, err := client.Admin(t.Context(), action, api.AdminRequest{SchemaVersion: "v2", ChannelDelivery: &request})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		raw, err := domain.EncodeStrict(response.Result)
		if err != nil {
			t.Fatal(err)
		}
		var result domain.ChannelDelivery
		if err := domain.DecodeStrict(raw, &result); err != nil || !result.Valid() {
			t.Fatal(result, err)
		}
		return result
	}
	prepare := api.ChannelDeliveryRequest{RunID: run.ID, EventSequence: sequence}
	request := api.AdminRequest{SchemaVersion: "v2", ChannelDelivery: &prepare}
	if _, err := common.Admin(t.Context(), "prepare-channel-delivery", request, api.Principal{AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	delivery := call("prepare-channel-delivery", prepare)
	claim := call("begin-channel-delivery", api.ChannelDeliveryRequest{DeliveryID: delivery.ID, Version: delivery.Version})
	if claim.Status != "sending" {
		t.Fatal(claim)
	}
	unknown := call("record-channel-delivery", api.ChannelDeliveryRequest{DeliveryID: claim.ID, Observation: &domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "unknown", FailureCode: "transport_error"}})
	if unknown.Status != "unknown" {
		t.Fatal(unknown)
	}
	read := call("read-channel-delivery", api.ChannelDeliveryRequest{DeliveryID: claim.ID})
	if read.Version != unknown.Version || read.Status != "unknown" {
		t.Fatal(read)
	}
	for _, mixed := range []api.ChannelDeliveryRequest{
		{DeliveryID: claim.ID, Version: claim.Version},
		{DeliveryID: claim.ID, RunID: run.ID},
		{DeliveryID: claim.ID, Observation: &domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "sent", ExternalMessageID: "spoof"}},
	} {
		if _, err := common.Admin(t.Context(), "read-channel-delivery", api.AdminRequest{SchemaVersion: "v2", ChannelDelivery: &mixed}, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal(err)
		}
	}
}
