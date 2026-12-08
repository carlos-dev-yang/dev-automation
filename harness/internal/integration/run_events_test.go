package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func eventRuns(t *testing.T) (*sqlite.Store, *kernel.Service, domain.Run, domain.Run) {
	t.Helper()
	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	registerProject(t, store, "owner", "project", "repo")
	svc := testService(store)
	req := domain.IntakeRequest{Actor: "owner", Source: "events", ExternalKey: "first", ProjectID: "project", RepoID: "repo", Text: "inspect", Goal: domain.GoalAnswer}
	a, err := svc.Submit(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.ExternalKey = "second"
	b, err := svc.Submit(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return store, svc, a, b
}

func TestRunEventPagesPreserveGlobalCursorAndDoNotExposePayloadOrMutateRun(t *testing.T) {
	store, svc, run, other := eventRuns(t)
	err := store.Transact(t.Context(), func(tx ports.StateTx) error {
		for range 120 {
			for _, id := range []domain.RunID{run.ID, other.ID} {
				if err := tx.AppendEvent(t.Context(), domain.Event{RunID: id, Kind: "progress", EntityID: "step", Payload: "private-log-secret", CreatedAt: 1}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.ReadRunEvents(t.Context(), run.ID, "owner", domain.RunEventQuery{})
	if err != nil || len(page.Events) != 100 || !page.HasMore || page.NextSequence != page.Events[99].Sequence || page.NextSequence <= 100 {
		t.Fatal(page, err)
	}
	raw, err := domain.EncodeStrict(page)
	if err != nil || strings.Contains(string(raw), "payload") || strings.Contains(string(raw), "private-log-secret") {
		t.Fatal(string(raw), err)
	}
	again, err := svc.ReadRunEvents(t.Context(), run.ID, "owner", domain.RunEventQuery{})
	if err != nil || !reflect.DeepEqual(page, again) {
		t.Fatal(again, err)
	}
	rest, err := svc.ReadRunEvents(t.Context(), run.ID, "owner", domain.RunEventQuery{AfterSequence: page.NextSequence})
	if err != nil || len(rest.Events) != 21 || rest.HasMore || rest.Events[0].Sequence <= page.NextSequence {
		t.Fatal(rest, err)
	}
	empty, err := svc.ReadRunEvents(t.Context(), run.ID, "owner", domain.RunEventQuery{AfterSequence: rest.NextSequence})
	if err != nil || len(empty.Events) != 0 || empty.HasMore || empty.NextSequence != rest.NextSequence {
		t.Fatal(empty, err)
	}
	all, err := store.Events(t.Context(), run.ID, 0)
	if err != nil || len(all) != 121 {
		t.Fatal(all, err)
	}
	for i, event := range append(page.Events, rest.Events...) {
		if event.Sequence != all[i].Sequence || event.RunID != run.ID {
			t.Fatal(event, all[i])
		}
	}
	current, err := store.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(run, current) {
		t.Fatal(current, err)
	}
	if _, err := svc.ReadRunEvents(t.Context(), run.ID, "stranger", domain.RunEventQuery{}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := svc.ReadRunEvents(t.Context(), run.ID, "owner", domain.RunEventQuery{AfterSequence: -1}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal(err)
	}
}

func TestRunEventControlCannotWakeExecutionOrAcceptWorkerOrMixedPayload(t *testing.T) {
	_, svc, run, _ := eventRuns(t)
	common := api.NewManaged(svc, func() { t.Error("read woke execution") })
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Events: &domain.RunEventQuery{}}
	result, err := common.Control(t.Context(), "events", req, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	page, ok := result.(domain.RunEventPage)
	if !ok || len(page.Events) != 1 || page.Events[0].Kind != "run.accepted" {
		t.Fatal(result)
	}
	for _, p := range []api.Principal{{AttemptToken: "worker"}, {Actor: "owner", AttemptToken: "worker"}, {Actor: "stranger"}} {
		if _, err := common.Control(t.Context(), "events", req, p); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal(err)
		}
	}
	req.Answer = "unrelated"
	if _, err := common.Control(t.Context(), "events", req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal(err)
	}
	req.Answer = ""
	if _, err := common.Control(t.Context(), "cancel", req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svc.ReadRunEvents(ctx, run.ID, "owner", domain.RunEventQuery{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
