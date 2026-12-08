package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type mergerFixture struct {
	writes  int
	request domain.PRMergeRequest
}

func (m *mergerFixture) RequestMerge(_ context.Context, r domain.PRMergeRequest) error {
	m.writes++
	m.request = r
	return nil
}

func TestPRMergeApprovalWaitsForActualMergeWithoutRepeatingWrite(t *testing.T) {
	state, fs, original, provider, inspector, run, cmd := acceptanceFixture(t)
	if _, err := original.RequestAcceptancePublication(t.Context(), run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(original).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observation.Draft = false
	provider.observed.AppSlug = "fixture-acceptance"
	merger := &mergerFixture{}
	commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: strings.Repeat("e", 40), TreeOID: strings.Repeat("d", 40), Parents: []string{cmd.BaseOID, cmd.CandidateOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
	targets := &checkTargetReader{pr: provider.observation}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithPRReader(provider), kernel.WithPRMerger(merger), kernel.WithRemoteMergeConfirmation(commit, inspector), kernel.WithCheckCoverageReader(&coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed}}), kernel.WithProtectionReader(baselineReader(provider.observation.Repository, "classic")), kernel.WithServerCheckTargetReader(targets))
	// An independent parent-budget transition can advance the Run version after
	// publication without changing its candidate or policy. Merge is a NEW approval.
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error { return tx.CASRun(t.Context(), run, run.Version) }); err != nil {
		t.Fatal(err)
	}
	run.Version++
	if _, err := svc.RequestPRMerge(t.Context(), run.ID, "owner", cmd); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale merge approval accepted", err)
	}
	cmd.ExpectedRunVersion = run.Version
	cmd.CommandID = "merge-approved"
	if _, err := svc.RequestPRMerge(t.Context(), run.ID, "foreign", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	pending, err := svc.RequestPRMerge(t.Context(), run.ID, "owner", cmd)
	if err != nil || pending.Status != "pending" || merger.writes != 0 {
		t.Fatal(pending, err)
	}
	driver := kernel.NewPRMergeDriver(svc)
	if err := driver.Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	unknown, err := svc.ReadPRMerge(t.Context(), run.ID, "owner")
	if err != nil || unknown.Status != "unknown" || unknown.Coverage == nil || !unknown.Coverage.RequirementsSatisfied || merger.writes != 1 || merger.request.HeadOID != cmd.CandidateOID {
		t.Fatal(unknown, err, merger)
	}
	if err := driver.Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	if merger.writes != 1 {
		t.Fatal("repeated async merge")
	}
	provider.observation.State = domain.PRMerged
	provider.observation.ResultingOID = commit.observation.OID
	provider.observation.MergedAt = time.Now().UnixMilli()
	provider.observation.TestMergeOID = ""
	if _, err := svc.RequestMergeObservation(t.Context(), run.ID, "owner", domain.ReobserveCommand{CommandID: "merge-result", ExpectedRunVersion: run.Version, Reason: "check original action"}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	result, err := svc.ReadPRMerge(t.Context(), run.ID, "owner")
	if err != nil || result.Status != "succeeded" || result.Observation == nil || result.Observation.Merge == nil || !result.Observation.Merge.Confirmed() || merger.writes != 1 {
		t.Fatal(result, err)
	}
	cleanup, err := state.ReadFinalization(t.Context(), run.ID)
	if err != nil || cleanup.Status == "complete" {
		t.Fatal("missing post-merge cleanup scheduling", cleanup, err)
	}
}

func TestPRMergeCannotDispatchWhenRequiredCheckFails(t *testing.T) {
	state, fs, original, provider, inspector, run, cmd := acceptanceFixture(t)
	if _, err := original.RequestAcceptancePublication(t.Context(), run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(original).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observation.Draft = false
	merger := &mergerFixture{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithPRReader(provider), kernel.WithPRMerger(merger), kernel.WithRemoteMergeConfirmation(&mergeCommitReader{}, inspector), kernel.WithCheckCoverageReader(&coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}), kernel.WithProtectionReader(baselineReader(provider.observation.Repository, "classic")), kernel.WithServerCheckTargetReader(&checkTargetReader{pr: provider.observation}))
	cmd.CommandID = "missing-check"
	if _, err := svc.RequestPRMerge(t.Context(), run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewPRMergeDriver(svc).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	result, err := svc.ReadPRMerge(t.Context(), run.ID, "owner")
	if err != nil || result.Status != "failed" || merger.writes != 0 {
		t.Fatal(result, err)
	}
}

func TestPRMergePublicApprovalCancellationAndDispatch(t *testing.T) {
	state, fs, original, provider, inspector, run, cmd := acceptanceFixture(t)
	if _, err := original.RequestAcceptancePublication(t.Context(), run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(original).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observation.Draft = false
	provider.observed.AppSlug = "fixture-acceptance"
	merger := &mergerFixture{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithPRReader(provider), kernel.WithPRMerger(merger), kernel.WithRemoteMergeConfirmation(&mergeCommitReader{}, inspector), kernel.WithCheckCoverageReader(&coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed}}), kernel.WithProtectionReader(baselineReader(provider.observation.Repository, "classic")), kernel.WithServerCheckTargetReader(&checkTargetReader{pr: provider.observation}))
	common := api.NewManaged(svc, nil)
	auth, err := protocol.OperatorAuth("owner", strings.Repeat("c", 32))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, strings.Repeat("c", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, PRMerge: &cmd}
	if _, err := common.Control(t.Context(), "merge_pr", req, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	req.Acceptance = &cmd
	if _, err := common.Control(t.Context(), "merge_pr", req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed action", err)
	}
	req.Acceptance = nil
	if response, err := client.Control(t.Context(), "merge_pr", req); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	req.PRMerge = nil
	if response, err := client.Control(t.Context(), "merge_status", req); err != nil || response.Error != nil || merger.writes != 0 {
		t.Fatal(response, err)
	}
	// Drive through the real coordinator, not a separate channel execution path.
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{PRMerge: kernel.NewPRMergeDriver(svc)})
	if _, err := driver.Advance(t.Context(), run.ID, false); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("fixture intentionally lacks finalization driver", err)
	}
	if merger.writes != 1 {
		t.Fatal("common coordinator did not dispatch", merger.writes)
	}
	req.Version = run.Version
	if _, err := common.Control(t.Context(), "cancel_merge", req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled dispatched merge", err)
	}
}
