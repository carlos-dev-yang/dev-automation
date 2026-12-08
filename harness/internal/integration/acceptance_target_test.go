package integration_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

// A single approved target must survive publication, unknown recovery, and
// server coverage without another write or reinterpretation as HEAD evidence.
func TestAcceptanceTestMergePublicationAndCoverage(t *testing.T) {
	for _, lost := range []bool{false, true} {
		t.Run(map[bool]string{false: "confirmed", true: "lost_response"}[lost], func(t *testing.T) {
			state, fs, _, provider, inspector, run, cmd := acceptanceFixture(t)
			cmd.TestMergeOID = provider.observation.TestMergeOID
			commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: cmd.TestMergeOID, TreeOID: strings.Repeat("d", 40), Parents: []string{cmd.BaseOID, cmd.CandidateOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
			checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
			targets := &checkTargetReader{pr: provider.observation, mode: "test_merge"}
			svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithAcceptancePublisher(provider, inspector), kernel.WithRemoteMergeConfirmation(commit, inspector), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(baselineReader(provider.observation.Repository, "classic")), kernel.WithServerCheckTargetReader(targets))
			pending, err := svc.RequestAcceptancePublication(t.Context(), run.ID, "owner", cmd)
			if err != nil || pending.PublishRequest().HeadOID != cmd.TestMergeOID || provider.writes != 0 {
				t.Fatal(pending, err)
			}
			changed := cmd
			changed.TestMergeOID = strings.Repeat("e", 40)
			if _, err := svc.RequestAcceptancePublication(t.Context(), run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("approval target changed", err)
			}
			provider.lose = lost
			driver := kernel.NewAcceptanceDriver(svc)
			err = driver.Advance(t.Context(), run.ID, false)
			if lost && err == nil || !lost && err != nil {
				t.Fatal(err)
			}
			if lost {
				unknown, err := svc.ReadAcceptancePublication(t.Context(), run.ID, "owner")
				if err != nil || unknown.Status != "unknown" || unknown.TestMerge == nil {
					t.Fatal(unknown, err)
				}
				if _, err := svc.RequestAcceptanceObservation(t.Context(), run.ID, "owner", domain.ReobserveCommand{CommandID: "recover-target", ExpectedRunVersion: run.Version, Reason: "read exact prior target"}); err != nil {
					t.Fatal(err)
				}
				if err := driver.Advance(t.Context(), run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			published, err := svc.ReadAcceptancePublication(t.Context(), run.ID, "owner")
			if err != nil || published.Status != "succeeded" || published.TestMerge == nil || !published.TargetProven() || provider.writes != 1 || provider.published.HeadOID != cmd.TestMergeOID {
				t.Fatal(published, err)
			}
			provider.observed.AppSlug = "fixture-acceptance"
			checks.checks["harness/acceptance"] = provider.observed
			observe := domain.CheckCoverageCommand(cmd)
			observe.CommandID = "target-checks"
			receipt, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", observe)
			if err != nil || !receipt.RequirementsSatisfied || receipt.AcceptanceTargetOID != cmd.TestMergeOID || receipt.Server.TargetBefore.TargetOID != cmd.TestMergeOID || provider.writes != 1 {
				t.Fatal(receipt, err)
			}
			if _, err := svc.ObserveRequiredChecks(t.Context(), run.ID, "owner", observe); !errors.Is(err, domain.ErrInvalidRequest) {
				t.Fatal("test merge requested as head-only coverage", err)
			}
			targets.mode = ""
			observe.CommandID = "head-changed"
			receipt, err = svc.ObserveServerChecks(t.Context(), run.ID, "owner", observe)
			if err != nil || receipt.RequirementsSatisfied {
				t.Fatal("selected target ignored", receipt, err)
			}
		})
	}
}

func TestAcceptanceTestMergeRejectsUnprovenTargetBeforeWrite(t *testing.T) {
	for _, name := range []string{"tree", "parents", "drift", "missing_capability"} {
		t.Run(name, func(t *testing.T) {
			state, fs, _, provider, inspector, run, cmd := acceptanceFixture(t)
			cmd.TestMergeOID = provider.observation.TestMergeOID
			commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: cmd.TestMergeOID, TreeOID: strings.Repeat("d", 40), Parents: []string{cmd.BaseOID, cmd.CandidateOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
			opts := []kernel.Option{kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithAcceptancePublisher(provider, inspector)}
			if name != "missing_capability" {
				opts = append(opts, kernel.WithRemoteMergeConfirmation(commit, inspector))
			}
			svc := testService(state, opts...)
			switch name {
			case "tree":
				commit.observation.TreeOID = strings.Repeat("e", 40)
			case "parents":
				commit.observation.Parents = []string{cmd.CandidateOID, cmd.BaseOID}
			case "drift":
				commit.beforeReturn = func() { provider.observation.TestMergeOID = strings.Repeat("e", 40) }
			}
			_, err := svc.RequestAcceptancePublication(t.Context(), run.ID, "owner", cmd)
			if name == "missing_capability" {
				if !errors.Is(err, domain.ErrUnsupported) || provider.writes != 0 {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := kernel.NewAcceptanceDriver(svc).Advance(t.Context(), run.ID, false); err != nil {
				t.Fatal(err)
			}
			result, err := svc.ReadAcceptancePublication(t.Context(), run.ID, "owner")
			if err != nil || result.Status != "failed" || provider.writes != 0 {
				t.Fatal(result, err)
			}
		})
	}
}
