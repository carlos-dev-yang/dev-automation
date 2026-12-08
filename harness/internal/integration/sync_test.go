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

type syncAdapter struct {
	calls, observations int
	fail, notSent       bool
	observed            domain.RemoteRefObservation
	before              func(domain.SyncRecord)
	duringObservation   func()
}

func (*syncAdapter) InspectSyncRemote(context.Context, domain.Project, domain.SyncRemoteRegistration) error {
	return nil // transport validation is exercised by real Git adapter tests
}
func (a *syncAdapter) SyncCommit(_ context.Context, r domain.SyncRecord) (domain.RemoteRefObservation, error) {
	a.calls++
	if a.before != nil {
		a.before(r)
	}
	if a.notSent {
		return domain.RemoteRefObservation{}, &domain.SyncNotSent{Cause: domain.ErrConflict}
	}
	a.observed = domain.RemoteRefObservation{Exists: true, OID: r.Command.CandidateOID}
	if a.fail {
		return domain.RemoteRefObservation{}, errors.New("reply lost")
	}
	return a.observed, nil
}
func (a *syncAdapter) ObserveSync(context.Context, domain.SyncRecord) (domain.RemoteRefObservation, error) {
	a.observations++
	if a.duringObservation != nil {
		a.duringObservation()
	}
	return a.observed, nil
}

func TestSyncBindsRegisteredRemoteAuthorityAndDurableExactCandidate(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	adapter := &syncAdapter{fail: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner", "other"}), kernel.WithSyncRemoteInspector(adapter))
	registration := domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/project.git", StableRef: "refs/heads/main"}
	if _, err := svc.RegisterSyncRemote(ctx, "other", registration); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("other operator registered owner's remote", err)
	}
	remote, err := svc.RegisterSyncRemote(ctx, "owner", registration)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := svc.RegisterSyncRemote(ctx, "owner", registration); err != nil || same != remote {
		t.Fatal("registration not idempotent", same, err)
	}
	changed := registration
	changed.Endpoint = "https://example.invalid/foreign.git"
	if _, err := svc.RegisterSyncRemote(ctx, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("endpoint silently replaced", err)
	}
	cmd := domain.SyncCommand{CommandID: "sync-one", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "owner approves exact candidate push"}
	if _, err := svc.RequestSync(ctx, run.ID, "other", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign actor approved sync", err)
	}
	wrong := cmd
	wrong.CandidateOID = strings.Repeat("b", 40)
	if _, err := svc.RequestSync(ctx, run.ID, "owner", wrong); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unverified OID accepted", err)
	}
	wrong = cmd
	wrong.ExpectedRunVersion++
	if _, err := svc.RequestSync(ctx, run.ID, "owner", wrong); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale version accepted", err)
	}
	wrong = cmd
	wrong.RemoteID = "unregistered"
	if _, err := svc.RequestSync(ctx, run.ID, "owner", wrong); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unregistered remote accepted", err)
	}
	intent, err := svc.RequestSync(ctx, run.ID, "owner", cmd)
	if err != nil || intent.TargetRef != "refs/heads/codex/"+string(run.ID) || intent.Remote != remote || intent.Status != "pending" {
		t.Fatal(intent, err)
	}
	if same, err := svc.RequestSync(ctx, run.ID, "owner", cmd); err != nil || same.EffectID != intent.EffectID {
		t.Fatal(same, err)
	}
	wrong = cmd
	wrong.Reason = "changed approval"
	if _, err := svc.RequestSync(ctx, run.ID, "owner", wrong); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("changed payload replayed", err)
	}
	adapter.before = func(sent domain.SyncRecord) {
		stored, err := svc.ReadSync(ctx, run.ID, "owner")
		if err != nil || stored.Status != "executing" || stored.Command != cmd || sent.Remote != remote || stored.BatchID == "" || stored.ContractHash == "" {
			t.Fatal("unrecorded/unbound dispatch", stored, err)
		}
		if _, err := svc.CancelSync(ctx, run.ID, "owner", run.Version); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("in-flight action falsely cancelled", err)
		}
	}
	driver := kernel.NewSyncDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("reply loss hidden")
	}
	unknown, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || unknown.Status != "unknown" {
		t.Fatal(unknown, err)
	}
	for range 3 {
		if err := driver.Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if adapter.calls != 1 || adapter.observations != 0 {
		t.Fatal("normal polling repeated uncertain action", adapter)
	}
	// Reconstruct kernel with the same actual SQLite/evidence stores. Recovery is read only.
	svc = testService(state, kernel.WithEvidence(fs))
	driver = kernel.NewSyncDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	observed, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || observed.Status != "succeeded" || !observed.Observation.Exists || observed.Observation.OID != oid || observed.ObservedAt == 0 || adapter.calls != 1 || adapter.observations != 1 {
		t.Fatal(observed, err, adapter)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	if current.Version != run.Version || current.Request.Goal != domain.GoalValidated || current.Status != domain.RunDone || len(attempts) != 3 {
		t.Fatal("sync changed completed run or spawned worker", current, len(attempts))
	}
}

func TestSyncCancellationMissingEvidenceAndRecordLoss(t *testing.T) {
	for _, scenario := range []string{"cancelled", "missing_evidence", "not_sent", "record_lost", "remote_changed", "remote_absent", "stable_target"} {
		t.Run(scenario, func(t *testing.T) {
			state, fs, _, run, oid := validatedIntegrationRun(t)
			ctx := context.Background()
			adapter := &syncAdapter{}
			svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
			stable := "refs/heads/main"
			if scenario == "stable_target" {
				stable = "refs/heads/codex/" + string(run.ID)
			}
			_, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo", StableRef: stable})
			if err != nil {
				t.Fatal(err)
			}
			cmd := domain.SyncCommand{CommandID: scenario, ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve work branch sync"}
			intent, err := svc.RequestSync(ctx, run.ID, "owner", cmd)
			if scenario == "stable_target" {
				if !errors.Is(err, domain.ErrConflict) {
					t.Fatal("stable branch bypassed PR", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := kernel.NewFinalizationDriver(svc, nil).Advance(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			ids, err := state.DispatchRuns(ctx, "", 10)
			if err != nil || len(ids) != 1 || ids[0] != run.ID {
				t.Fatal("cleanup hid sync intent", ids, err)
			}
			want, calls := "failed", 0
			switch scenario {
			case "cancelled":
				if _, err := svc.CancelSync(ctx, run.ID, "owner", run.Version); err != nil {
					t.Fatal(err)
				}
				want = "cancelled"
			case "missing_evidence":
				svc = testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: intent.Candidate.Manifest.ID}))
			case "not_sent":
				adapter.notSent, calls = true, 1
			case "record_lost":
				svc = testService(&rejectSyncRecord{StateStore: state}, kernel.WithEvidence(fs))
				want, calls = "executing", 1
			case "remote_changed", "remote_absent":
				adapter.fail = true
				want, calls = "unknown", 1
			}
			driver := kernel.NewSyncDriver(svc, adapter)
			_ = driver.Advance(ctx, run.ID, false)
			got, err := svc.ReadSync(ctx, run.ID, "owner")
			if err != nil || got.Status != want || adapter.calls != calls {
				t.Fatal("wrong disposition", got, err, adapter)
			}
			svc = testService(state, kernel.WithEvidence(fs))
			driver = kernel.NewSyncDriver(svc, adapter)
			if scenario == "remote_changed" {
				adapter.observed = domain.RemoteRefObservation{Exists: true, OID: strings.Repeat("b", 40)}
			}
			if scenario == "remote_absent" {
				adapter.observed = domain.RemoteRefObservation{}
			}
			if err := driver.Advance(ctx, run.ID, true); err != nil {
				t.Fatal(err)
			}
			if scenario == "record_lost" {
				want = "succeeded"
			}
			for range 2 {
				if err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			got, err = svc.ReadSync(ctx, run.ID, "owner")
			if err != nil || got.Status != want || adapter.calls != calls {
				t.Fatal("recovery repeated write", got, err, adapter)
			}
			if scenario == "remote_absent" && (got.ObservedAt == 0 || got.Observation.Exists || adapter.observations != 1) {
				t.Fatal("known absence lost", got, adapter)
			}
		})
	}
}

type rejectSyncRecord struct{ ports.StateStore }
type rejectSyncTx struct{ ports.StateTx }

func (s *rejectSyncRecord) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectSyncTx{tx}) })
}
func (t rejectSyncTx) WriteManagedEffect(ctx context.Context, e domain.Effect, from string) error {
	if e.Kind == "git_sync" && e.State == "succeeded" {
		return errors.New("sync result commit lost")
	}
	return t.StateTx.WriteManagedEffect(ctx, e, from)
}

func TestSyncControlKeepsWorkerAuthorityAndOtherCommandsSeparate(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	adapter := &syncAdapter{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	wakes := 0
	common := api.NewManaged(svc, func() { wakes++ }, api.WithAdministration(fs, t.TempDir()))
	remote := domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo.git", StableRef: "refs/heads/main"}
	admin := api.AdminRequest{SchemaVersion: "v2", SyncRemote: &remote}
	if _, err := common.Admin(ctx, "register-sync-remote", admin, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("worker registered remote", err)
	}
	owner := api.Principal{Actor: "owner"}
	if _, err := common.Admin(ctx, "register-sync-remote", admin, owner); err != nil {
		t.Fatal(err)
	}
	cmd := domain.SyncCommand{CommandID: "approve-sync", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve push"}
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Sync: &cmd}
	for _, principal := range []api.Principal{{AttemptToken: "worker"}, {Actor: "owner", AttemptToken: "worker"}, {Actor: "foreign"}} {
		if _, err := common.Control(ctx, "sync", req, principal); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("wrong principal gained push", principal, err)
		}
	}
	for _, action := range []string{"status", "sync_status", "cancel_sync", "integrate_local"} {
		if _, err := common.Control(ctx, action, req, owner); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal("sync approval accepted as another command", action, err)
		}
	}
	req.Answer = "implicit approval"
	if _, err := common.Control(ctx, "sync", req, owner); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed decision accepted", err)
	}
	req.Answer = ""
	if _, err := common.Control(ctx, "sync", req, owner); err != nil || wakes != 1 {
		t.Fatal(err, wakes)
	}
	cancel := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Version: run.Version}
	if _, err := common.Control(ctx, "cancel_sync", cancel, owner); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewSyncDriver(svc, adapter).Advance(ctx, run.ID, false); err != nil || adapter.calls != 0 {
		t.Fatal("cancelled approval dispatched", err, adapter)
	}
}

func TestSyncUnknownDoesNotResetCompletedCleanupCoordinator(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	adapter := &syncAdapter{fail: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	cmd := domain.SyncCommand{CommandID: "uncertain", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve push"}
	if _, err := svc.RequestSync(ctx, run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	sync := kernel.NewSyncDriver(svc, adapter)
	if err := sync.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	adapter.observed = domain.RemoteRefObservation{}
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Sync: sync, Finalization: kernel.NewFinalizationDriver(svc, nil)})
	complete, err := driver.Advance(ctx, run.ID, true)
	if err != nil || complete || adapter.observations != 1 {
		t.Fatal("unresolved sync discarded", complete, err, adapter)
	}
	for range 3 {
		complete, err = driver.Advance(ctx, run.ID, false)
		if err != nil || complete || adapter.observations != 1 || adapter.calls != 1 {
			t.Fatal("unknown polling repeated network work", complete, err, adapter)
		}
	}
}

func TestSyncRecoveryObservationIsBoundedEvenWhenFinalizationFails(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	adapter := &syncAdapter{fail: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "once", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve"}); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewSyncDriver(svc, adapter).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("reply loss hidden")
	}
	final, err := state.ReadFinalization(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	broken := testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: final.Manifest.ID}))
	adapter.observed = domain.RemoteRefObservation{}
	driver := kernel.NewRunDriver(broken, kernel.RunDrivers{Sync: kernel.NewSyncDriver(broken, adapter), Finalization: kernel.NewFinalizationDriver(broken, nil)})
	for range 3 {
		if _, err := driver.Advance(ctx, run.ID, true); !errors.Is(err, domain.ErrEvidenceUnavailable) {
			t.Fatal("fixture did not block finalization", err)
		}
	}
	if adapter.observations != 1 || adapter.calls != 1 {
		t.Fatal("finalization failure repeated independent remote observation", adapter)
	}
	// A fresh daemon/driver may re-observe once after external state changes.
	if err := kernel.NewSyncDriver(svc, adapter).Advance(ctx, run.ID, true); err != nil || adapter.observations != 2 {
		t.Fatal("new recovery lifetime lost observation opportunity", err, adapter)
	}
}

func TestSyncObservationRecordFailureCannotRepeatTheRead(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	adapter := &syncAdapter{fail: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "once", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve"}); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewSyncDriver(svc, adapter).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost reply hidden")
	}
	failing := testService(&rejectSyncRecord{StateStore: state}, kernel.WithEvidence(fs))
	driver := kernel.NewSyncDriver(failing, adapter)
	if err := driver.Advance(ctx, run.ID, true); err == nil {
		t.Fatal("observation record failure hidden")
	}
	for range 2 {
		if err := driver.Advance(ctx, run.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || got.Status != "unknown" || got.ObservationSession == "" || adapter.observations != 1 || adapter.calls != 1 {
		t.Fatal("result transaction failure repeated observation", got, err, adapter)
	}
	if !got.ObservationActive {
		t.Fatal("lost result cleared in-flight marker", got)
	}
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", domain.ReobserveCommand{CommandID: "after-lost-record", ExpectedRunVersion: run.Version, Reason: "read again"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unresolved in-flight result accepted new permit", err)
	}
	if err := kernel.NewSyncDriver(svc, adapter).Advance(ctx, run.ID, true); err != nil || adapter.observations != 2 {
		t.Fatal("new lifetime could not recover lost record", err, adapter)
	}
	got, err = svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || got.Status != "succeeded" || got.ObservationActive {
		t.Fatal("recovery did not finish the observation", got, err)
	}

}
