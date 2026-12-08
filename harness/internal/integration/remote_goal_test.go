package integration_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestRemoteGoalsKeepOriginalRunUntilTheirEvidenceExists(t *testing.T) {
	for _, scenario := range []string{"pr_ready", "merged", "cancel_pending"} {
		t.Run(scenario, func(t *testing.T) {
			goal := domain.CompletionGoal(scenario)
			if scenario == "cancel_pending" {
				goal = domain.GoalMerged
			}
			state, fs, _, run, oid := verifiedIntegrationRun(t, goal)
			provider := &acceptanceProvider{prReaderFixture: prReaderFixture{observation: domain.PRObservation{Repository: domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}, ID: "91", Number: 7, URL: "https://github.com/fixture/project/pull/7", State: domain.PROpen, HeadRepositoryID: "42", HeadRef: "codex/" + string(run.ID), HeadOID: oid, BaseRef: "main", BaseOID: strings.Repeat("b", 40), Mergeability: domain.PRMergePossible, TestMergeOID: strings.Repeat("c", 40), ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}}
			inspector := &acceptanceInspector{}
			syncer := &syncAdapter{}
			checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
			targets := &checkTargetReader{pr: provider.observation}
			commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: strings.Repeat("e", 40), TreeOID: strings.Repeat("d", 40), Parents: []string{provider.observation.BaseOID, oid}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
			svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(syncer), kernel.WithPRReader(provider), kernel.WithAcceptancePublisher(provider, inspector), kernel.WithRemoteMergeConfirmation(commit, inspector), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(baselineReader(provider.observation.Repository, "classic")), kernel.WithServerCheckTargetReader(targets))
			waiting, err := svc.AwaitRemoteGoal(t.Context(), run.ID)
			if err != nil || waiting.Status != domain.RunWaiting || waiting.Request.Goal != goal || waiting.InputHash != run.InputHash {
				t.Fatal(waiting, err)
			}
			if _, err := svc.FinishRun(t.Context(), run.ID); err == nil {
				t.Fatal("local result completed remote goal")
			}
			if _, err := state.ReadFinalization(t.Context(), run.ID); !errors.Is(err, domain.ErrNotFound) {
				t.Fatal("early cleanup", err)
			}
			if _, err := svc.RegisterSyncRemote(t.Context(), "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://github.com/fixture/project.git", StableRef: "refs/heads/main"}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.RequestSync(t.Context(), run.ID, "owner", domain.SyncCommand{CommandID: "sync", ExpectedRunVersion: waiting.Version, RemoteID: "origin", CandidateOID: oid, Reason: "deliver exact candidate"}); err != nil {
				t.Fatal(err)
			}
			if err := kernel.NewSyncDriver(svc, syncer).Advance(t.Context(), run.ID, false); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.RegisterPRRepository(t.Context(), "owner", domain.PRRepositoryRegistration{ProjectID: "p", RemoteID: "origin", Repository: provider.observation.Repository}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.ObservePR(t.Context(), run.ID, "owner", domain.PRObserveCommand{CommandID: "link", ExpectedRunVersion: waiting.Version, RemoteID: "origin", Number: 7, Reason: "link candidate"}); err != nil {
				t.Fatal(err)
			}
			check := domain.TrustedCheck{Name: "harness/acceptance", AppID: 19}
			policy, err := svc.SetIntegrationPolicy(t.Context(), "owner", domain.IntegrationPolicyCommand{CommandID: "policy", ProjectID: "p", RemoteID: "origin", Definition: domain.IntegrationPolicyDefinition{RequestedBaselineMode: "enforced", ApprovalPolicy: "owner_exact_candidate", MergeStrategy: "merge", AcceptanceCheck: &check, RequiredChecks: []domain.TrustedCheck{check}}, Reason: "configured policy"})
			if err != nil {
				t.Fatal(err)
			}
			cmd := domain.AcceptancePublishCommand{CommandID: "acceptance", ExpectedRunVersion: waiting.Version, RemoteID: "origin", CandidateOID: oid, BaseOID: provider.observation.BaseOID, PolicyRevision: policy.Revision, PolicyHash: policy.Hash, Reason: "approve verified candidate"}
			if _, err := svc.RequestAcceptancePublication(t.Context(), run.ID, "owner", cmd); err != nil {
				t.Fatal(err)
			}
			if scenario == "cancel_pending" {
				if err := svc.Cancel(t.Context(), run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
				if err := kernel.NewAcceptanceDriver(svc).Advance(t.Context(), run.ID, false); err != nil {
					t.Fatal(err)
				}
				publication, err := svc.ReadAcceptancePublication(t.Context(), run.ID, "owner")
				if err != nil || publication.Status != "cancelled" || provider.writes != 0 {
					t.Fatal(publication, err)
				}
				cancelled, err := svc.FinishRun(t.Context(), run.ID)
				if err != nil || cancelled.Status != domain.RunCancelled {
					t.Fatal(cancelled, err)
				}
				return
			}
			if err := kernel.NewAcceptanceDriver(svc).Advance(t.Context(), run.ID, false); err != nil {
				t.Fatal(err)
			}
			provider.observed.AppSlug = "fixture-acceptance"
			checks.checks[check.Name] = provider.observed
			if goal == domain.GoalPRReady {
				cmd.CommandID = "ready"
				if _, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", domain.CheckCoverageCommand(cmd)); err != nil {
					t.Fatal(err)
				}
				provider.observation.Draft = true
				targets.pr.Draft = true
				if _, err := svc.AcceptPRReady(t.Context(), run.ID, "owner", cmd); !errors.Is(err, domain.ErrConflict) {
					t.Fatal("stale successful coverage accepted draft PR", err)
				}
				provider.observation.Draft = false
				targets.pr.Draft = false
				if _, err := api.NewManaged(svc, nil).Control(t.Context(), "accept_pr_ready", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, PRMerge: &cmd}, api.Principal{Actor: "owner"}); err != nil {
					t.Fatal(err)
				}
				// A completed approval is an idempotent receipt, not a new observation.
				targets.pr.Draft = true
				if _, err := svc.AcceptPRReady(t.Context(), run.ID, "owner", cmd); err != nil {
					t.Fatal("ready approval replay", err)
				}
			} else {
				provider.observation.State = domain.PRMerged
				provider.observation.TestMergeOID = ""
				provider.observation.ResultingOID = commit.observation.OID
				provider.observation.MergedAt = time.Now().UnixMilli()
				if _, err := svc.ObservePR(t.Context(), run.ID, "owner", domain.PRObserveCommand{CommandID: "actual-merge", ExpectedRunVersion: waiting.Version, RemoteID: "origin", Number: 7, Reason: "observe actual result"}); err != nil {
					t.Fatal(err)
				}
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
			if _, err := driver.Advance(t.Context(), run.ID, false); err != nil {
				t.Fatal(err)
			}
			done, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || done.Status != domain.RunDone || done.ID != run.ID || done.Request.Goal != goal || done.InputHash != run.InputHash {
				t.Fatal(done, err)
			}
			attempts, err := state.Attempts(t.Context(), run.ID)
			if err != nil || len(attempts) != 3 {
				t.Fatal("remote goal issued extra model calls", len(attempts), err)
			}
			if _, err := state.ReadFinalization(t.Context(), run.ID); err != nil {
				t.Fatal("missing terminal cleanup", err)
			}
		})
	}
}
