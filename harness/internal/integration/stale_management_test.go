package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestStaleManagementApprovalSettlesBeforeDispatchAndAllowsFinalization(t *testing.T) {
	for _, kind := range []string{"sync", "local"} {
		for _, change := range []string{"child", "grant", "cancel_children"} {
			t.Run(kind+"/"+change, func(t *testing.T) {
				ctx := context.Background()
				state, fs, _, parent, oid := validatedIntegrationRun(t)
				syncAdapter := &syncAdapter{}
				localAdapter := &localIntegrator{}
				svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(syncAdapter))
				child := func() {
					t.Helper()
					current, _ := state.ReadRun(ctx, parent.ID)
					if _, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ProjectID: "p", RepoID: "r", ExternalKey: "management-followup", Text: "bounded follow-up", Goal: domain.GoalAnswer, BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: current.Version, Reason: "charge source goal"}}); err != nil {
						t.Fatal(err)
					}
				}
				if change != "child" {
					child()
				}
				approved, _ := state.ReadRun(ctx, parent.ID)
				var effect domain.EffectID
				if kind == "sync" {
					if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://example.invalid/repo", StableRef: "refs/heads/main"}); err != nil {
						t.Fatal(err)
					}
					intent, err := svc.RequestSync(ctx, parent.ID, "owner", domain.SyncCommand{CommandID: "approved", ExpectedRunVersion: approved.Version, RemoteID: "origin", CandidateOID: oid, Reason: "exact candidate"})
					if err != nil {
						t.Fatal(err)
					}
					effect = intent.EffectID
				} else {
					intent, err := svc.RequestLocalIntegration(ctx, parent.ID, "owner", domain.LocalIntegrationCommand{CommandID: "approved", ExpectedRunVersion: approved.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "exact candidate"})
					if err != nil {
						t.Fatal(err)
					}
					effect = intent.EffectID
				}
				switch change {
				case "child":
					child()
				case "grant":
					if _, err := svc.GrantRunBudget(ctx, parent.ID, "owner", domain.BudgetGrantCommand{CommandID: "more", ExpectedVersion: approved.Version, AdditionalCalls: 2, Reason: "fund follow-up"}); err != nil {
						t.Fatal(err)
					}
				case "cancel_children":
					if err := svc.Cancel(ctx, parent.ID, "owner"); err != nil {
						t.Fatal(err)
					}
				}
				drivers := kernel.RunDrivers{Finalization: kernel.NewFinalizationDriver(svc, nil)}
				if kind == "sync" {
					drivers.Sync = kernel.NewSyncDriver(svc, syncAdapter)
				} else {
					drivers.Integration = kernel.NewLocalIntegrationDriver(svc, localAdapter)
				}
				driver := kernel.NewRunDriver(svc, drivers)
				for range 3 {
					complete, err := driver.Advance(ctx, parent.ID, false)
					if err != nil || !complete {
						t.Fatal("stale pending action blocked cleanup", complete, err)
					}
				}
				var stored domain.Effect
				err := state.Transact(ctx, func(tx ports.StateTx) error { var err error; stored, err = tx.ReadEffect(ctx, effect); return err })
				if err != nil || stored.State != "failed" || stored.ExecutionTries != 0 || syncAdapter.calls != 0 || syncAdapter.observations != 0 || localAdapter.calls != 0 || localAdapter.observations != 0 {
					t.Fatal("stale approval dispatched or remained pending", stored, err, syncAdapter, localAdapter)
				}
				if kind == "sync" {
					record, err := svc.ReadSync(ctx, parent.ID, "owner")
					if err != nil || record.FailureCode != "approval_stale" || record.Command.ExpectedRunVersion != approved.Version || record.ObservedAt != 0 {
						t.Fatal(record, err)
					}
				} else {
					record, err := svc.ReadLocalIntegration(ctx, parent.ID, "owner")
					if err != nil || record.FailureCode != "approval_stale" || record.Command.ExpectedRunVersion != approved.Version || record.ObservedAt != 0 {
						t.Fatal(record, err)
					}
				}
				final, err := state.ReadFinalization(ctx, parent.ID)
				if err != nil || final.Status != "complete" {
					t.Fatal(final, err)
				}
			})
		}
	}
}
