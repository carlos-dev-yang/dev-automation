package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestManagedAPIPreservesIntakeAndKeepsUserAuthorityOutOfWorkerScope(t *testing.T) {
	state, svc, _ := plannedRun(t)
	ctx := context.Background()
	wakes := 0
	service := api.NewManaged(svc, func() { wakes++ })
	request := api.Request{SchemaVersion: "v2", CommandID: "request-one", ProjectID: "p", Payload: []byte(`{"source":"chat","external_key":"external-42","repo_id":"r","text":"original text","payload":"{\"nested\":true}","attachments":[{"ref":"attachment","hash":"hash"}],"goal":"answer","routing":{"grade":"lean","risk_reviewed":true,"assessment":{"intent":"inquiry","requirements_clear":true,"single_slice":false,"non_normative_confirmed":false,"paths":[],"risk_flags":[]}}}`)}
	first, err := service.Invoke(ctx, "submit", request, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	accepted, ok := first.(api.RunReceipt)
	if !ok || accepted.RunID == "" || accepted.Status != domain.RunPlanning {
		t.Fatalf("acceptance claimed completion: %+v", first)
	}
	duplicate, err := service.Invoke(ctx, "submit", request, api.Principal{Actor: "owner"})
	if err != nil || duplicate != first {
		t.Fatal("retry duplicated intake", err)
	}
	saved, err := state.ReadRun(ctx, accepted.RunID)
	if err != nil || saved.Request.Text != "original text" || saved.Request.Payload != `{"nested":true}` || saved.Request.ExternalKey != "external-42" || len(saved.Request.Attachments) != 1 || saved.Request.Actor != "owner" || saved.Request.Routing == nil || saved.Request.Routing.Grade != "lean" {
		t.Fatalf("lost intake: %+v %v", saved, err)
	}
	if _, err := service.Invoke(ctx, "submit", request, api.Principal{Actor: "intruder"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign project accepted", err)
	}
	read := api.Request{SchemaVersion: "v2", ProjectID: "p", Read: &api.ReadRequest{ResourceType: "run", RunID: accepted.RunID}}
	if _, err := service.Invoke(ctx, "read", read, api.Principal{Actor: "intruder"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign Run disclosed", err)
	}
	if _, err := service.Invoke(ctx, "read", read, api.Principal{AttemptToken: "worker"}); err == nil {
		t.Fatal("worker borrowed user read")
	}
	if _, err := service.Control(ctx, "cancel", api.ControlRequest{SchemaVersion: "v2", RunID: accepted.RunID}, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("mixed authority cancelled Run", err)
	}
	if _, err := service.Control(ctx, "cancel", api.ControlRequest{SchemaVersion: "v2", RunID: accepted.RunID}, api.Principal{Actor: "owner"}); err != nil {
		t.Fatal(err)
	}
	status, err := service.Invoke(ctx, "read", read, api.Principal{Actor: "owner"})
	if err != nil || status.(api.RunStatus).Run.Status != domain.RunStopping {
		t.Fatalf("cancel claimed done: %+v %v", status, err)
	}
	if wakes != 3 {
		t.Fatalf("wake before accepted action or missing committed action: %d", wakes)
	}
}
