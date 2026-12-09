package integration_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRemoteRetryRequiresConfirmedFailureAndNewApprovalWithinPersistentLimit(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := t.Context()
	adapter := &syncAdapter{notSent: true}
	options := []kernel.Option{kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter)}
	svc := testService(state, options...)
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/project.git", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	initial, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "first", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "push reviewed branch"})
	if err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewSyncDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("expected not-sent failure")
	}
	current, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || current.Status != "failed" {
		t.Fatal(current, err)
	}
	for i, commandID := range []string{"second", "third"} {
		command := domain.RemoteRetryCommand{CommandID: commandID, Kind: "git_sync", PreviousEffectID: current.EffectID, ExpectedRunVersion: run.Version, CandidateOID: oid, Reason: "explicit retry same reviewed action"}
		receipt, err := svc.RetryRemoteAction(ctx, run.ID, "owner", command)
		if err != nil || receipt.Attempt != i+2 || receipt.EffectID == current.EffectID {
			t.Fatal(receipt, err)
		}
		repeat, err := testService(state, options...).RetryRemoteAction(ctx, run.ID, "owner", command)
		if err != nil || !reflect.DeepEqual(receipt, repeat) {
			t.Fatal("approval replay sent again", repeat, err)
		}
		if err := driver.Advance(ctx, run.ID, false); err == nil {
			t.Fatal("expected not-sent failure")
		}
		current, err = svc.ReadSync(ctx, run.ID, "owner")
		if err != nil || current.Status != "failed" {
			t.Fatal(current, err)
		}
	}
	if adapter.calls != 3 {
		t.Fatal("duplicate dispatch", adapter.calls)
	}
	exhausted := domain.RemoteRetryCommand{CommandID: "fourth", Kind: "git_sync", PreviousEffectID: current.EffectID, ExpectedRunVersion: run.Version, CandidateOID: oid, Reason: "over limit"}
	if _, err := svc.RetryRemoteAction(ctx, run.ID, "owner", exhausted); !errors.Is(err, domain.ErrRecoveryExhausted) {
		t.Fatal("unbounded remote writes", err)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		old, err := tx.ReadEffect(ctx, initial.EffectID)
		if err != nil {
			return err
		}
		if old.State != "failed" {
			return domain.ErrConflict
		}
		return nil
	}); err != nil {
		t.Fatal("history overwritten", err)
	}
	history, err := svc.RemoteRetryHistory(ctx, run.ID, "owner")
	if err != nil || len(history) != 2 {
		t.Fatal(history, err)
	}
	// A separate unknown action is never a confirmed failure, even with approval.
	provider := &prManagementFixture{loseResponse: true}
	_, _, prsvc, prrun, prcmd := prCreationFixture(t, provider)
	pr, err := prsvc.RequestPRCreation(ctx, prrun.ID, "owner", prcmd)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewPRCreationDriver(prsvc).Advance(ctx, prrun.ID, false); err == nil {
		t.Fatal("expected lost response")
	}
	if _, err := prsvc.RetryRemoteAction(ctx, prrun.ID, "owner", domain.RemoteRetryCommand{CommandID: "retry-unknown", Kind: "create_pr", PreviousEffectID: pr.EffectID, ExpectedRunVersion: prrun.Version, CandidateOID: prcmd.CandidateOID, Reason: "must not resend"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unknown retransmitted", err)
	}
	if provider.creates != 1 {
		t.Fatal(provider.creates)
	}
}

func TestAcceptanceAndMergeRetryRevalidateFrozenAuthorityBeforeDispatch(t *testing.T) {
	state, fs, svc, provider, inspector, run, cmd := acceptanceFixture(t)
	ctx := t.Context()
	initial, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", cmd)
	if err != nil {
		t.Fatal(err)
	}
	inspector.reject = true
	if err := kernel.NewAcceptanceDriver(svc).Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	failed, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
	if err != nil || failed.Status != "failed" || provider.writes != 0 {
		t.Fatal(failed, err, provider.writes)
	}
	retry, err := svc.RetryRemoteAction(ctx, run.ID, "owner", domain.RemoteRetryCommand{CommandID: "accept-again", Kind: "publish_acceptance", PreviousEffectID: initial.EffectID, ExpectedRunVersion: run.Version, CandidateOID: cmd.CandidateOID, Reason: "external preflight corrected"})
	if err != nil {
		t.Fatal(err)
	}
	inspector.reject = false
	if err := kernel.NewAcceptanceDriver(svc).Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	accepted, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
	if err != nil || accepted.Status != "succeeded" || accepted.EffectID != retry.EffectID || provider.writes != 1 {
		t.Fatal(accepted, err, provider.writes)
	}
	provider.observation.Draft = true
	provider.observed.AppSlug = "fixture-acceptance"
	merger := &mergerFixture{}
	commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: strings.Repeat("e", 40), TreeOID: strings.Repeat("d", 40), Parents: []string{cmd.BaseOID, cmd.CandidateOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
	targets := &checkTargetReader{pr: provider.observation}
	mergeSvc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithPRReader(provider), kernel.WithPRMerger(merger), kernel.WithRemoteMergeConfirmation(commit, inspector), kernel.WithCheckCoverageReader(&coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed}}), kernel.WithProtectionReader(baselineReader(provider.observation.Repository, "classic")), kernel.WithServerCheckTargetReader(targets))
	cmd.CommandID = "merge-first"
	pending, err := mergeSvc.RequestPRMerge(ctx, run.ID, "owner", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewPRMergeDriver(mergeSvc).Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	failedMerge, err := mergeSvc.ReadPRMerge(ctx, run.ID, "owner")
	if err != nil || failedMerge.Status != "failed" || merger.writes != 0 {
		t.Fatal(failedMerge, err)
	}
	provider.observation.Draft = false
	targets.pr = provider.observation
	mergeRetry, err := mergeSvc.RetryRemoteAction(ctx, run.ID, "owner", domain.RemoteRetryCommand{CommandID: "merge-again", Kind: "merge_pr", PreviousEffectID: pending.EffectID, ExpectedRunVersion: run.Version, CandidateOID: cmd.CandidateOID, Reason: "draft explicitly removed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewPRMergeDriver(mergeSvc).Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	observed, err := mergeSvc.ReadPRMerge(ctx, run.ID, "owner")
	if err != nil || observed.EffectID != mergeRetry.EffectID || observed.Status != "unknown" || merger.writes != 1 {
		t.Fatal(observed, err, merger.writes)
	}
}

func TestSyncedGoalRetriesConfirmedFailureAndCompletesSameRun(t *testing.T) {
	ctx := t.Context()
	state, fs, _, run, oid := verifiedIntegrationRun(t, domain.GoalSynced)
	adapter := &syncAdapter{notSent: true}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(adapter))
	waiting, err := svc.AwaitSyncApproval(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/project.git", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	initial, err := svc.RequestSync(ctx, run.ID, "owner", domain.SyncCommand{CommandID: "first", ExpectedRunVersion: waiting.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve reviewed branch"})
	if err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Sync: kernel.NewSyncDriver(svc, adapter), Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
	if _, err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("missing not-sent failure")
	}
	failed, err := state.ReadRun(ctx, run.ID)
	if err != nil || failed.Status != domain.RunWaiting || failed.WaitReason != "sync_failed" {
		t.Fatal(failed, err)
	}
	retry, err := svc.RetryRemoteAction(ctx, run.ID, "owner", domain.RemoteRetryCommand{CommandID: "retry", Kind: "git_sync", PreviousEffectID: initial.EffectID, ExpectedRunVersion: failed.Version, CandidateOID: oid, Reason: "transport corrected, approve new attempt"})
	if err != nil {
		t.Fatal("confirmed synced goal failure cannot be retried", err)
	}
	adapter.notSent = false
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunDone || current.ID != run.ID || current.InputHash != run.InputHash || adapter.calls != 2 {
		t.Fatal(current, err, adapter.calls)
	}
	observed, err := svc.ReadSync(ctx, run.ID, "owner")
	if err != nil || observed.EffectID != retry.EffectID || observed.Status != "succeeded" || observed.Observation.OID != oid {
		t.Fatal(observed, err)
	}
	if _, err := state.ReadFinalization(ctx, run.ID); err != nil {
		t.Fatal("missing completion cleanup", err)
	}
}
