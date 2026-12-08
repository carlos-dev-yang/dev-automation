package integration_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

type checkTargetReader struct {
	pr    domain.PRObservation
	mode  string
	calls int
}

func (s *checkTargetReader) ReadPRCheckTarget(_ context.Context, request domain.PRCheckTargetRequest) (domain.PRCheckTargetObservation, error) {
	s.calls++
	now := time.Now().UnixMilli()
	head := domain.CommitSignals{Repository: request.PR.Repository, OID: request.HeadOID, HasChecks: true, Statuses: []domain.CommitStatus{}, ObservedAt: now, ProviderVersion: "fixture"}
	merge := head
	merge.OID, merge.HasChecks = s.pr.TestMergeOID, false
	target, kind := head.OID, "head"
	if s.mode == "test_merge" {
		merge.HasChecks = true
		target, kind = merge.OID, "test_merge"
	}
	if s.mode == "status_failure" || s.mode == "status_changed" && s.calls > 1 {
		head.Statuses = []domain.CommitStatus{{ID: 7, Context: "HARNESS/ACCEPTANCE", State: "failure", UpdatedAt: 1796688000000}}
	}
	return domain.PRCheckTargetObservation{Version: "github-check-target-v1", Request: request, Before: s.pr, After: s.pr, Head: head, TestMerge: merge, TargetOID: target, TargetKind: kind, StartedAt: now, CompletedAt: now}, nil
}

func TestServerCheckCoveragePublicReadIsExplicitAndUsesExistingReceipt(t *testing.T) {
	state, fs, _, provider, _, run, publish := acceptanceFixture(t)
	checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
	protection := baselineReader(provider.observation.Repository, "classic")
	targets := &checkTargetReader{pr: provider.observation}
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(protection), kernel.WithServerCheckTargetReader(targets))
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
	c := domain.CheckCoverageCommand(publish)
	c.CommandID = "public-server-checks"
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, CheckCoverage: &c}
	if _, err := common.Control(t.Context(), "observe_server_checks", req, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if response, err := client.Control(t.Context(), "observe_server_checks", req); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	reads := targets.calls
	if reads != 2 || provider.writes != 0 {
		t.Fatal("missing explicit target read", reads, provider.writes)
	}
	query := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, CheckObservation: &domain.CheckObservationQuery{CommandID: c.CommandID}}
	response, err := client.Control(t.Context(), "check_observation", query)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var receipt domain.CheckCoverageReceipt
	if err := domain.DecodeStrict(raw, &receipt); err != nil || !receipt.Valid() || receipt.Scope != "policy_and_server_status_checks" || receipt.RequirementsSatisfied || targets.calls != reads {
		t.Fatal(receipt, err)
	}
	// Existing light head observation never calls the new target capability.
	c.CommandID = "public-head-only"
	if response, err := client.Control(t.Context(), "observe_checks", req); err != nil || response.Error != nil || targets.calls != reads {
		t.Fatal(response, err)
	}
	req.Version = run.Version
	if _, err := common.Control(t.Context(), "observe_server_checks", req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed control accepted", err)
	}
}

func TestServerCheckCoverageRecordsActualRequirementsAndTargetWithoutRunPromotion(t *testing.T) {
	state, fs, original, provider, _, run, publish := acceptanceFixture(t)
	if _, err := original.RequestAcceptancePublication(t.Context(), run.ID, "owner", publish); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(original).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observed.AppSlug = "fixture-acceptance"
	ci := *provider.observed
	ci.ID, ci.AppID, ci.AppSlug, ci.Name, ci.ExternalID = 83, 27, "fixture-security", "security", "security-run"
	checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed, "security": &ci}}
	protection := baselineReader(provider.observation.Repository, "ruleset")
	protection.classic.ChecksAbsent = true
	protection.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"harness/acceptance","integration_id":19},{"context":"security","integration_id":27}]}`)
	syncBaselineRules(protection)
	targets := &checkTargetReader{pr: provider.observation}
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(protection), kernel.WithServerCheckTargetReader(targets))
	c := domain.CheckCoverageCommand(publish)
	c.CommandID = "server-checks"
	r, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c)
	if err != nil || r.Scope != "policy_and_server_status_checks" || r.Server == nil || !r.RequirementsSatisfied || len(r.Server.Entries) != 2 || len(r.Entries) != 0 || r.Server.Entries[1].Observation == nil || r.Server.Entries[1].Observation.AppID != 27 {
		t.Fatal(r, err)
	}
	reads, targetReads := checks.calls, targets.calls
	if reads != 2 {
		t.Fatal("same selected check was fetched twice", reads)
	}
	again, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c)
	if err != nil || !reflect.DeepEqual(again, r) || checks.calls != reads || targets.calls != targetReads || provider.writes != 1 {
		t.Fatal("replay repeated provider work", again, err)
	}
	if _, err := svc.ObserveRequiredChecks(t.Context(), run.ID, "owner", c); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("same command reinterpreted as another observation scope", err)
	}
	legacy := r
	legacy.Server = new(domain.ServerCheckCoverage)
	*legacy.Server = *r.Server
	legacy.Server.Version = "server-status-checks-v1"
	legacy.Command.CommandID = "historical-v1"
	legacy.Server.Protection.Command.CommandID = legacy.Command.CommandID
	legacy.Entries = []domain.CheckCoverageEntry{r.Server.Entries[0]}
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error { _, err := tx.InsertCheckCoverage(t.Context(), legacy); return err }); err != nil {
		t.Fatal(err)
	}
	historical, err := svc.ReadRequiredCheckObservation(t.Context(), run.ID, "owner", legacy.Command.CommandID)
	if err != nil || historical.Server.Version != "server-status-checks-v1" || len(historical.Entries) != 1 || !historical.RequirementsSatisfied {
		t.Fatal("historical scope reinterpreted", err)
	}
	actual, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(actual, run) {
		t.Fatal("observation promoted or reissued Run", actual, err)
	}
	// Remove a server requirement from the supplied receipt: persistence must
	// derive coverage from source facts, not accept a caller's PASS.
	r.Server.Entries = r.Server.Entries[:1]
	err = state.Transact(t.Context(), func(tx ports.StateTx) error {
		_, err := tx.InsertCheckCoverage(t.Context(), r)
		return err
	})
	if !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("truncated server coverage persisted", err)
	}
	for _, mode := range []string{"status_failure", "status_changed", "test_merge", "unbound_source", "missing_source"} {
		t.Run(mode, func(t *testing.T) {
			targets.mode, targets.calls = mode, 0
			if mode == "unbound_source" {
				protection.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"untrusted-ci"}]}`)
				syncBaselineRules(protection)
			}
			if mode == "missing_source" {
				protection.classicError = true
			}
			c.CommandID = mode
			failed, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c)
			if err != nil || failed.RequirementsSatisfied || failed.Server == nil {
				t.Fatal("uncertain server coverage became success", failed, err)
			}
			if mode == "status_failure" && failed.Server.Entries[0].Status != "unsatisfied" {
				t.Fatal("same-name failed status ignored", failed.Server)
			}
			if mode == "status_changed" && failed.Server.FailureCode != "check_target_changed" {
				t.Fatal("post-read status change ignored", failed.Server)
			}
			if mode == "test_merge" && failed.Server.Entries[0].FailureCode != "acceptance_target_unsupported" {
				t.Fatal("head acceptance reused on merge target", failed.Server)
			}
		})
	}
}

func TestServerCheckCoverageKeepsPolicyChecksOutsideServerRequirements(t *testing.T) {
	state, fs, original, provider, _, run, publish := acceptanceFixture(t)
	policy, err := original.ReadIntegrationPolicy(t.Context(), "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
	if err != nil {
		t.Fatal(err)
	}
	pc := policy.Command
	pc.CommandID, pc.ExpectedRevision = "extra-declared", policy.Revision
	pc.Definition.RequiredChecks = append(pc.Definition.RequiredChecks, domain.TrustedCheck{Name: "policy-ci", AppID: 20})
	policy, err = original.SetIntegrationPolicy(t.Context(), "owner", pc)
	if err != nil {
		t.Fatal(err)
	}
	publish.PolicyRevision, publish.PolicyHash = policy.Revision, policy.Hash
	checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
	protection := baselineReader(provider.observation.Repository, "classic")
	targets := &checkTargetReader{pr: provider.observation}
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(protection), kernel.WithServerCheckTargetReader(targets))
	c := domain.CheckCoverageCommand(publish)
	c.CommandID = "policy-plus-server"
	r, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c)
	if err != nil || r.Server == nil || len(r.Server.Entries) != 2 || r.Server.Entries[1].Check.Name != "policy-ci" || r.Server.Entries[1].Status != "missing" || r.RequirementsSatisfied || checks.calls != 2 {
		t.Fatal(r, err, checks.calls)
	}
}

func TestServerCheckCoveragePolicyOnlyStatusFailureCannotPass(t *testing.T) {
	state, fs, original, provider, _, run, publish := acceptanceFixture(t)
	if _, err := original.RequestAcceptancePublication(t.Context(), run.ID, "owner", publish); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(original).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observed.AppSlug = "fixture-acceptance"
	ci := *provider.observed
	ci.ID, ci.AppID, ci.AppSlug, ci.Name, ci.ExternalID = 83, 27, "fixture-security", "security", "security-run"
	checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed, "security": &ci}}
	protection := baselineReader(provider.observation.Repository, "ruleset")
	protection.classic.ChecksAbsent = true
	protection.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"security","integration_id":27}]}`)
	syncBaselineRules(protection)
	targets := &checkTargetReader{pr: provider.observation, mode: "status_failure"}
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(protection), kernel.WithServerCheckTargetReader(targets))
	c := domain.CheckCoverageCommand(publish)
	c.CommandID = "policy-status-failure"
	r, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c)
	if err != nil || r.RequirementsSatisfied {
		t.Fatal("policy-only failed status was omitted", err, r.RequirementsSatisfied)
	}
}

func TestServerCheckCoverageDoesNotPersistWithoutEventOrGrantUnknownCapability(t *testing.T) {
	state, fs, _, provider, _, run, publish := acceptanceFixture(t)
	checks := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
	protection := baselineReader(provider.observation.Repository, "classic")
	targets := &checkTargetReader{pr: provider.observation}
	svc := testService(rejectCheckCoverageEvent{state}, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(checks), kernel.WithProtectionReader(protection), kernel.WithServerCheckTargetReader(targets))
	c := domain.CheckCoverageCommand(publish)
	c.CommandID = "storage-failure"
	if _, err := svc.ObserveServerChecks(t.Context(), run.ID, "foreign", c); !errors.Is(err, domain.ErrUnauthorized) || targets.calls != 0 || checks.calls != 0 {
		t.Fatal(err)
	}
	if r, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c); err == nil || r.Sequence != 0 {
		t.Fatal(r, err)
	}
	if _, err := svc.ReadRequiredCheckObservation(t.Context(), run.ID, "owner", c.CommandID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("partial receipt survived rollback", err)
	}
	unconfigured := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}))
	if _, err := unconfigured.ObserveServerChecks(t.Context(), run.ID, "owner", c); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("unconfigured target observation claimed success", err)
	}
	c.PolicyHash = strings.Repeat("0", 64)
	before := targets.calls
	if _, err := svc.ObserveServerChecks(t.Context(), run.ID, "owner", c); !errors.Is(err, domain.ErrConflict) || targets.calls != before {
		t.Fatal("stale policy used provider", err)
	}
}
