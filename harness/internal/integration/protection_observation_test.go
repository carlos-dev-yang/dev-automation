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

type protectionReader struct {
	classic      domain.BranchProtectionObservation
	active       domain.BranchRulesObservation
	detail       domain.RulesetObservation
	calls        int
	beforeDetail func()
	classicError bool
}

func (p *protectionReader) ReadBranchProtection(_ context.Context, _ domain.BranchProtectionRequest) (domain.BranchProtectionObservation, error) {
	p.calls++
	if p.classicError {
		return domain.BranchProtectionObservation{}, errors.New("policy inaccessible")
	}
	return p.classic, nil
}
func (p *protectionReader) ReadBranchRules(_ context.Context, _ domain.BranchProtectionRequest) (domain.BranchRulesObservation, error) {
	p.calls++
	return p.active, nil
}
func (p *protectionReader) ReadRuleset(_ context.Context, _ domain.RulesetRequest) (domain.RulesetObservation, error) {
	p.calls++
	if p.beforeDetail != nil {
		p.beforeDetail()
	}
	return p.detail, nil
}
func protectionReaderFixture(repository domain.PRRepository) *protectionReader {
	now := time.Now().UnixMilli()
	parameters := []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"harness/acceptance","integration_id":19}]}`)
	return &protectionReader{
		classic: domain.BranchProtectionObservation{Repository: repository, Branch: "main", Scope: "classic", ObservedAt: now, ProviderVersion: "fixture"},
		active:  domain.BranchRulesObservation{Repository: repository, Branch: "main", Scope: "active_rulesets", Rules: []domain.BranchRule{{RulesetID: 51, SourceType: "Organization", Source: "fixture", Type: "required_status_checks", Parameters: parameters}}, ObservedAt: now, ProviderVersion: "fixture"},
		detail:  domain.RulesetObservation{Repository: repository, ID: 51, SourceType: "Organization", Source: "fixture", Name: "Baseline", Target: "branch", Enforcement: "active", Rules: []domain.RulesetRule{{Type: "required_status_checks", Parameters: parameters}}, ObservedAt: now, ProviderVersion: "fixture"},
	}
}
func TestProtectionObservationKeepsPolicyAndUnknownFactsWithoutExecution(t *testing.T) {
	state, _, _, provider, _, run, publish := acceptanceFixture(t)
	reader := protectionReaderFixture(provider.observation.Repository)
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
	command := domain.ProtectionObserveCommand{CommandID: "hidden-bypass", ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "inspect current server policy"}
	if _, err := svc.ObserveIntegrationProtection(t.Context(), "foreign", command); !errors.Is(err, domain.ErrUnauthorized) || reader.calls != 0 {
		t.Fatal(err, reader.calls)
	}
	first, err := svc.ObserveIntegrationProtection(t.Context(), "owner", command)
	if err != nil || first.Sequence <= 0 || first.Scope != "server_protection_facts" || !first.BasisCurrent || !first.SourcesConsistent || len(first.Rulesets) != 1 || first.Rulesets[0].BypassActors != nil {
		t.Fatal(first, err)
	}
	reads := reader.calls
	replay, err := svc.ObserveIntegrationProtection(t.Context(), "owner", command)
	if err != nil || !reflect.DeepEqual(replay, first) || reader.calls != reads {
		t.Fatal(replay, err, reader.calls)
	}
	reader.detail.BypassActors = []domain.RulesetBypassActor{}
	command.CommandID = "visible-empty-bypass"
	second, err := svc.ObserveIntegrationProtection(t.Context(), "owner", command)
	if err != nil || second.Sequence <= first.Sequence || second.Rulesets[0].BypassActors == nil || len(second.Rulesets[0].BypassActors) != 0 {
		t.Fatal(second, err)
	}
	prior, err := svc.ReadIntegrationProtection(t.Context(), "owner", domain.ProtectionObservationQuery{ProjectID: "p", RemoteID: "origin", CommandID: "hidden-bypass"})
	if err != nil || !reflect.DeepEqual(prior, first) {
		t.Fatal("historical facts overwritten", prior, err)
	}
	actual, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(actual, run) || provider.writes != 0 {
		t.Fatal("observation issued work or promoted Run", actual, err)
	}
}
func TestProtectionObservationPreservesPartialOrStaleSources(t *testing.T) {
	for _, mode := range []string{"policy_changed", "rules_changed", "classic_unavailable", "detail_unbound", "parameters_changed"} {
		t.Run(mode, func(t *testing.T) {
			state, _, _, provider, _, _, publish := acceptanceFixture(t)
			reader := protectionReaderFixture(provider.observation.Repository)
			svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
			switch mode {
			case "classic_unavailable":
				reader.classicError = true
			case "parameters_changed":
				reader.detail.Rules[0].Parameters = []byte(strings.Replace(string(reader.detail.Rules[0].Parameters), "true", "false", 1))
			case "detail_unbound":
				reader.detail.ID = 52
			case "rules_changed":
				reader.beforeDetail = func() {
					reader.active.Rules = append(reader.active.Rules, domain.BranchRule{RulesetID: 51, SourceType: "Organization", Source: "fixture", Type: "deletion"})
				}
			case "policy_changed":
				reader.beforeDetail = func() {
					policy, err := svc.ReadIntegrationPolicy(t.Context(), "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
					if err != nil {
						t.Fatal(err)
					}
					next := policy.Command
					next.CommandID = "changed-while-reading"
					next.ExpectedRevision = policy.Revision
					next.Definition.MergeStrategy = "squash"
					if _, err := svc.SetIntegrationPolicy(t.Context(), "owner", next); err != nil {
						t.Fatal(err)
					}
				}
			}
			command := domain.ProtectionObserveCommand{CommandID: mode, ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "retain actual partial facts"}
			r, err := svc.ObserveIntegrationProtection(t.Context(), "owner", command)
			if err != nil || r.Sequence <= 0 || r.ActiveBefore == nil || r.ActiveAfter == nil || r.Policy.Revision != publish.PolicyRevision {
				t.Fatal(r, err)
			}
			if mode == "policy_changed" {
				if r.BasisCurrent || len(r.Rulesets) != 1 {
					t.Fatal("stale policy or actual facts lost", r)
				}
			} else if r.SourcesConsistent || len(r.Failures) == 0 {
				t.Fatal("incomplete sources accepted", r)
			}
			if mode == "rules_changed" && len(r.ActiveBefore.Rules) != 1 {
				t.Fatal("earlier observation overwritten", r)
			}
		})
	}
}

type rejectProtectionStore struct{ ports.StateStore }
type rejectProtectionTx struct{ ports.StateTx }

func (s rejectProtectionStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectProtectionTx{tx}) })
}
func (t rejectProtectionTx) InsertProtectionObservation(context.Context, domain.ProtectionObservation) (int64, error) {
	return 0, errors.New("storage unavailable")
}
func TestProtectionObservationSaveFailureDoesNotReturnSuccess(t *testing.T) {
	state, _, _, provider, _, _, publish := acceptanceFixture(t)
	reader := protectionReaderFixture(provider.observation.Repository)
	failing := testService(rejectProtectionStore{state}, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
	command := domain.ProtectionObserveCommand{CommandID: "save-failed", ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "inspect current policy"}
	if r, err := failing.ObserveIntegrationProtection(t.Context(), "owner", command); err == nil || r.Sequence != 0 {
		t.Fatal(r, err)
	}
	if _, err := failing.ReadIntegrationProtection(t.Context(), "owner", domain.ProtectionObservationQuery{ProjectID: "p", RemoteID: "origin", CommandID: command.CommandID}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestProtectionObservationPublicControlPreservesOwnerAndReceipt(t *testing.T) {
	state, fs, _, provider, _, _, publish := acceptanceFixture(t)
	reader := baselineReader(provider.observation.Repository, "ruleset")
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
	common := api.NewManaged(svc, nil, api.WithAdministration(fs, t.TempDir()))
	auth, err := protocol.OperatorAuth("owner", strings.Repeat("d", 32))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, strings.Repeat("d", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	command := domain.ProtectionObserveCommand{CommandID: "public-protection", ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "inspect policy via common API"}
	req := api.AdminRequest{SchemaVersion: "v2", ProtectionObserve: &command}
	if _, err := common.Admin(t.Context(), "observe-protection", req, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) || reader.calls != 0 {
		t.Fatal(err, reader.calls)
	}
	mixed := req
	mixed.IntegrationPolicyQuery = &domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"}
	if _, err := common.Admin(t.Context(), "observe-protection", mixed, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) || reader.calls != 0 {
		t.Fatal(err, reader.calls)
	}
	response, err := client.Admin(t.Context(), "observe-protection", req)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	query := domain.ProtectionObservationQuery{ProjectID: "p", RemoteID: "origin", CommandID: command.CommandID}
	calls := reader.calls
	response, err = client.Admin(t.Context(), "read-protection", api.AdminRequest{SchemaVersion: "v2", ProtectionObservation: &query})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var record domain.ProtectionObservation
	if err := domain.DecodeStrict(raw, &record); err != nil || !record.Valid() || record.BaselineAssessment == nil || record.BaselineAssessment.Status != "confirmed" || record.Sequence <= 0 || reader.calls != calls || provider.writes != 0 {
		t.Fatal(record, err, reader.calls)
	}
}
