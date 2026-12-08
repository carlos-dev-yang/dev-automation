package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestOwnerCanRequestOneSyncObservationWithoutResendingWrite(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	adapter := &syncAdapter{fail: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "write-once", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve"}); err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewSyncDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("reply loss hidden")
	}
	adapter.observed = domain.RemoteRefObservation{}
	if err := driver.Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	cmd := domain.ReobserveCommand{CommandID: "read-one", ExpectedRunVersion: run.Version, Reason: "check remote after connectivity restored"}
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "foreign", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign actor granted observation", err)
	}
	stale := cmd
	stale.ExpectedRunVersion++
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale observation granted", err)
	}
	// A lost approval receipt must roll back its permit in the same SQLite tx.
	broken := testService(&rejectObservationGrant{StateStore: state}, kernel.WithEvidence(fs))
	if _, err := broken.RequestSyncObservation(ctx, run.ID, "owner", cmd); err == nil {
		t.Fatal("receipt failure hidden")
	}
	afterFailure, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || afterFailure.ObservationPending() {
		t.Fatal("failed receipt left a permit", afterFailure, err)
	}
	wakes := 0
	common := api.NewManaged(svc, func() { wakes++ })
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Reobserve: &cmd}
	for _, principal := range []api.Principal{{Actor: "owner", AttemptToken: "worker"}, {Actor: "foreign"}} {
		if _, err := common.Control(ctx, "observe_sync", req, principal); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("wrong principal granted read", err)
		}
	}
	owner := api.Principal{Actor: "owner"}
	for _, action := range []string{"sync", "sync_status", "cancel_sync", "integrate_local", "status"} {
		if _, err := common.Control(ctx, action, req, owner); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal("read permit used as another command", action, err)
		}
	}
	req.Answer = "mixed"
	if _, err := common.Control(ctx, "observe_sync", req, owner); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed decision accepted", err)
	}
	req.Answer = ""
	value, err := common.Control(ctx, "observe_sync", req, owner)
	first, ok := value.(domain.ReobservationGrant)
	if !ok || wakes != 1 {
		t.Fatal(value, err, wakes)
	}
	if err != nil || first.Command != cmd {
		t.Fatal(first, err)
	}
	if replay, err := svc.RequestSyncObservation(ctx, run.ID, "owner", cmd); err != nil || replay != first {
		t.Fatal("approval not idempotent", replay, err)
	}
	changed := cmd
	changed.Reason = "changed authority"
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("same ID changed payload", err)
	}
	second := cmd
	second.CommandID = "read-two"
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", second); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stacked observation grants", err)
	}
	for range 3 {
		if err := driver.Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if adapter.observations != 2 || adapter.calls != 1 {
		t.Fatal("one grant repeated external action", adapter)
	}
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", second); err != nil {
		t.Fatal(err)
	}
	adapter.observed = domain.RemoteRefObservation{Exists: true, OID: oid}
	adapter.duringObservation = func() {
		next := cmd
		next.CommandID = "racing-third"
		if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", next); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("next permit invalidated in-flight observation", err)
		}
	}
	if err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	if replay, err := svc.RequestSyncObservation(ctx, run.ID, "owner", cmd); err != nil || replay != first {
		t.Fatal("old replay queued another observation", replay, err)
	}
	third := cmd
	third.CommandID = "read-three"
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", third); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("completed action reopened", err)
	}
	if err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || got.Status != "succeeded" || adapter.observations != 3 || adapter.calls != 1 {
		t.Fatal(got, err, adapter)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	if current.Version != run.Version || current.Request.Goal != domain.GoalValidated {
		t.Fatal("read approval changed Run", current)
	}
}

func TestOwnerCanReobserveLocalIntegrationWithoutRepeatingRefUpdate(t *testing.T) {
	_, _, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	cmd := domain.LocalIntegrationCommand{CommandID: "write-once", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "approve integration"}
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	adapter := &localIntegrator{fail: true}
	driver := kernel.NewLocalIntegrationDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("reply loss hidden")
	}
	adapter.oid = cmd.ExpectedStableOID
	if err := driver.Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	read := domain.ReobserveCommand{CommandID: "read-one", ExpectedRunVersion: run.Version, Reason: "observe restored stable state"}
	if _, err := api.NewManaged(svc, nil).Control(ctx, "observe_integration", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Reobserve: &read}, api.Principal{Actor: "owner"}); err != nil {
		t.Fatal(err)
	}
	adapter.oid = oid
	adapter.duringObservation = func() {
		next := read
		next.CommandID = "racing-next"
		if _, err := svc.RequestLocalObservation(ctx, run.ID, "owner", next); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("next permit invalidated in-flight observation", err)
		}
	}
	for range 2 {
		if err := driver.Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || got.Status != "succeeded" || adapter.calls != 1 || adapter.observations != 2 {
		t.Fatal(got, err, adapter)
	}
}

type rejectObservationGrant struct{ ports.StateStore }
type rejectObservationGrantTx struct{ ports.StateTx }

func (s *rejectObservationGrant) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectObservationGrantTx{tx}) })
}
func (t rejectObservationGrantTx) AppendEvent(ctx context.Context, e domain.Event) error {
	if e.Kind == "management.observation_granted" {
		return errors.New("receipt commit failed")
	}
	return t.StateTx.AppendEvent(ctx, e)
}
