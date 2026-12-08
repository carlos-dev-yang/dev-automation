package integration_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestSyncedGoalKeepsOneRunUntilApprovedRemoteObservation(t *testing.T) {
	ctx := t.Context()
	state, fs, _, run, oid := verifiedIntegrationRun(t, domain.GoalSynced)
	adapter := &syncAdapter{fail: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("local verification satisfied remote goal")
	}
	waiting, err := svc.AwaitSyncApproval(ctx, run.ID)
	if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "sync_approval" || waiting.Request.Goal != domain.GoalSynced || waiting.InputHash != run.InputHash {
		t.Fatal(waiting, err)
	}
	if same, err := svc.AwaitSyncApproval(ctx, run.ID); err != nil || !reflect.DeepEqual(same, waiting) {
		t.Fatal("repeat preparation changed authority", same, err)
	}
	if _, err := state.ReadFinalization(ctx, run.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("premature cleanup intent", err)
	}
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Sync: kernel.NewSyncDriver(svc, adapter), Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil), Finalization: kernel.NewFinalizationDriver(svc, nil)})
	for range 3 {
		if done, err := driver.Advance(ctx, run.ID, false); err != nil || done {
			t.Fatal(done, err)
		}
	}
	if adapter.calls != 0 || adapter.observations != 0 {
		t.Fatal("approval wait did external work", adapter)
	}
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/project.git", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	command := domain.SyncCommand{CommandID: "approved-sync", ExpectedRunVersion: waiting.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve exact candidate"}
	if _, err := svc.RequestSync(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunWaiting || current.WaitReason != "sync_failed" || adapter.calls != 1 {
		t.Fatal(current, err, adapter)
	}
	for range 3 {
		if _, err := driver.Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if adapter.calls != 1 || adapter.observations != 0 {
		t.Fatal("polling repeated sync", adapter)
	}
	if _, err := svc.RequestSyncObservation(ctx, run.ID, "owner", domain.ReobserveCommand{CommandID: "observe-remote", ExpectedRunVersion: current.Version, Reason: "confirm prior write"}); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	current, err = state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunDone || current.Request.Goal != domain.GoalSynced || current.InputHash != run.InputHash || current.ID != run.ID || adapter.calls != 1 || adapter.observations != 1 {
		t.Fatal(current, err, adapter)
	}
	if _, err := state.ReadFinalization(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	result, err := svc.ReadValidatedResult(ctx, run.ID, "owner")
	if err != nil || result.Candidate.Target.Commit.OID != oid {
		t.Fatal(result, err)
	}
	after, err := state.ReadBudget(ctx, run.ID)
	if err != nil || after != before {
		t.Fatal("sync spent model budget", before, after, err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 3 {
		t.Fatal("sync issued a worker", attempts, err)
	}
}
func TestSyncedGoalCancellationWinsBeforeAndDuringPush(t *testing.T) {
	for _, when := range []string{"before_approval", "pending", "in_flight"} {
		t.Run(when, func(t *testing.T) {
			ctx := t.Context()
			state, fs, _, run, oid := verifiedIntegrationRun(t, domain.GoalSynced)
			adapter := &syncAdapter{}
			svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
			waiting, err := svc.AwaitSyncApproval(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if when != "before_approval" {
				if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/project.git", StableRef: "refs/heads/main"}); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "sync", ExpectedRunVersion: waiting.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approved"}); err != nil {
					t.Fatal(err)
				}
			}
			cancel := func() {
				if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
			}
			if when == "in_flight" {
				adapter.before = func(domain.SyncRecord) { cancel() }
			} else {
				cancel()
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Sync: kernel.NewSyncDriver(svc, adapter), Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil), Finalization: kernel.NewFinalizationDriver(svc, nil)})
			for range 3 {
				if _, err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			got, err := state.ReadRun(ctx, run.ID)
			if err != nil || got.Status != domain.RunCancelled || !got.CancelRequested || got.Request.Goal != domain.GoalSynced {
				t.Fatal(got, err)
			}
			expected := 0
			if when == "in_flight" {
				expected = 1
			}
			if adapter.calls != expected {
				t.Fatal("cancel dispatch boundary", adapter)
			}
			if when != "before_approval" {
				action, err := svc.ReadSync(ctx, run.ID, "owner")
				if err != nil {
					t.Fatal(err)
				}
				status := "cancelled"
				if when == "in_flight" {
					status = "succeeded"
				}
				if action.Status != status {
					t.Fatal("lost actual effect or cancelled intent", action)
				}
			}
		})
	}
}

// A crash between remote success and local commit cannot complete the Run or
// cause another push. Terminal evidence remains required after reconciliation.
func TestSyncedGoalRecoversLostRecordWithoutBypassingEvidence(t *testing.T) {
	ctx := t.Context()
	state, fs, _, run, oid := verifiedIntegrationRun(t, domain.GoalSynced)
	adapter := &syncAdapter{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	waiting, err := svc.AwaitSyncApproval(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/project.git", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	intent, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "sync", ExpectedRunVersion: waiting.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approved"})
	if err != nil {
		t.Fatal(err)
	}
	failedStore := testService(&rejectSyncRecord{StateStore: state}, kernel.WithEvidence(fs))
	if err := kernel.NewSyncDriver(failedStore, adapter).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("result loss hidden")
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunWaiting {
		t.Fatal(current, err)
	}
	action, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || action.Status != "executing" || adapter.calls != 1 {
		t.Fatal(action, err)
	}
	// Recovery records the actual remote fact, but it is insufficient to finish
	// with unavailable final candidate evidence.
	unavailable := testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: intent.Candidate.Manifest.ID}))
	driver := kernel.NewRunDriver(unavailable, kernel.RunDrivers{Sync: kernel.NewSyncDriver(unavailable, adapter), Execution: kernel.NewExecutionDriver(unavailable, nil), Verification: kernel.NewVerificationDriver(unavailable, nil, nil)})
	if _, err := driver.Advance(ctx, run.ID, true); err == nil {
		t.Fatal("terminal evidence bypassed")
	}
	action, err = svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || action.Status != "succeeded" || adapter.calls != 1 || adapter.observations != 1 {
		t.Fatal("remote fact lost", action, err, adapter)
	}
	if _, err := state.ReadFinalization(ctx, run.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("cleanup without preserved evidence", err)
	}
	driver = kernel.NewRunDriver(svc, kernel.RunDrivers{Sync: kernel.NewSyncDriver(svc, adapter), Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	current, err = state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunDone || adapter.calls != 1 || adapter.observations != 1 {
		t.Fatal(current, err, adapter)
	}
}
