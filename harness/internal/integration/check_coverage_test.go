package integration_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

type coverageReader struct {
	checks     map[string]*domain.RemoteCheckObservation
	calls      int
	beforeRead func()
}

func TestPolicyCheckCoveragePublicReadUsesCommonAuthorityAndReceipt(t *testing.T) {
	state, fs, _, provider, _, run, publish := acceptanceFixture(t)
	reader := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(reader))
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
	command := domain.CheckCoverageCommand(publish)
	command.CommandID = "public-check-read"
	request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, CheckCoverage: &command}
	if _, err := common.Control(t.Context(), "observe_checks", request, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := common.Control(t.Context(), "status", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal(err)
	}
	if response, err := client.Control(t.Context(), "observe_checks", request); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	reads := reader.calls
	query := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, CheckObservation: &domain.CheckObservationQuery{CommandID: command.CommandID}}
	response, err := client.Control(t.Context(), "check_observation", query)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var receipt domain.CheckCoverageReceipt
	if err := domain.DecodeStrict(raw, &receipt); err != nil || receipt.Sequence <= 0 || receipt.Scope != "policy_head_checks" || receipt.RequirementsSatisfied || receipt.Entries[0].Status != "missing" || reader.calls != reads || provider.writes != 0 {
		t.Fatal(receipt, err, reader.calls, provider.writes)
	}
}

func (r *coverageReader) ReadCurrentCheck(_ context.Context, q domain.CurrentCheckRequest) (*domain.RemoteCheckObservation, error) {
	r.calls++
	if r.beforeRead != nil {
		r.beforeRead()
	}
	o := r.checks[q.Check.Name]
	if o == nil {
		return nil, nil
	}
	copy := *o
	return &copy, nil
}

func TestPolicyCheckCoverageRecordsProgressWithoutRepublishingOrChangingRun(t *testing.T) {
	state, fs, svc, provider, _, run, publish := acceptanceFixture(t)
	ctx := t.Context()
	policy, err := svc.ReadIntegrationPolicy(ctx, "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
	if err != nil {
		t.Fatal(err)
	}
	command := policy.Command
	command.CommandID, command.ExpectedRevision = "with-ci", policy.Revision
	command.Definition.RequiredChecks = append(command.Definition.RequiredChecks, domain.TrustedCheck{Name: "ci", AppID: 20})
	policy, err = svc.SetIntegrationPolicy(ctx, "owner", command)
	if err != nil {
		t.Fatal(err)
	}
	publish.PolicyRevision, publish.PolicyHash = policy.Revision, policy.Hash
	if _, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", publish); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(svc).Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observed.AppSlug = "fixture-acceptance"
	reader := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed}}
	svc = testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(reader))
	request := domain.CheckCoverageCommand(publish)
	request.CommandID = "missing-ci"
	if _, err := svc.ObserveRequiredChecks(ctx, run.ID, "foreign", request); !errors.Is(err, domain.ErrUnauthorized) || reader.calls != 0 {
		t.Fatal(err, reader.calls)
	}
	missing, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || missing.RequirementsSatisfied || !missing.BasisCurrent || len(missing.Entries) != 2 || missing.Entries[1].Status != "missing" {
		t.Fatal(missing, err)
	}
	reads := reader.calls
	if replay, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request); err != nil || !reflect.DeepEqual(replay, missing) || reader.calls != reads {
		t.Fatal(replay, err)
	}
	ci := *provider.observed
	ci.ID, ci.AppID, ci.AppSlug, ci.Name, ci.ExternalID = 83, 20, "fixture-ci", "ci", "ci-execution"
	ci.Status, ci.Conclusion, ci.CompletedAt = "queued", "", 0
	ci.SuiteStatus, ci.SuiteConclusion = "queued", ""
	reader.checks["ci"] = &ci
	request.CommandID = "pending-ci"
	pending, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || pending.RequirementsSatisfied || pending.Entries[1].Status != "pending" {
		t.Fatal(pending, err)
	}
	ci.Status, ci.Conclusion, ci.CompletedAt = "completed", "success", provider.observed.CompletedAt
	ci.SuiteStatus, ci.SuiteConclusion = "completed", "success"
	request.CommandID = "complete-ci"
	complete, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || !complete.RequirementsSatisfied || complete.Sequence <= pending.Sequence || complete.Scope != "policy_head_checks" || provider.writes != 1 {
		t.Fatal(complete, err, provider)
	}
	stored, err := svc.ReadRequiredCheckObservation(ctx, run.ID, "owner", "missing-ci")
	if err != nil || !reflect.DeepEqual(stored, missing) {
		t.Fatal("historical missing report overwritten", stored, err)
	}
	actual, err := state.ReadRun(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(actual, run) {
		t.Fatal("check observation promoted goal", actual, err)
	}
	ci.SuiteConclusion = "failure" // an optional job's failure is not required CI failure.
	request.CommandID = "optional-job-failed"
	optional, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || !optional.RequirementsSatisfied {
		t.Fatal(optional, err)
	}
	ci.AppSlug = "github-actions"
	ci.Workflow = &domain.CheckWorkflowOrigin{WorkflowID: 31, RunID: 41, RunNumber: 5, Attempt: 2, SuiteID: ci.SuiteID, CheckID: ci.ID, JobID: 51, Event: "push", ObservedAt: ci.ObservedAt}
	ci.SuiteStatus, ci.SuiteConclusion = "in_progress", ""
	request.CommandID = "optional-job-running"
	optional, err = svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || !optional.RequirementsSatisfied {
		t.Fatal("current completed job blocked by optional work", optional, err)
	}
	ci.Workflow = nil
	request.CommandID = "unproven-actions-origin"
	unproven, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || unproven.RequirementsSatisfied || unproven.Entries[1].Status != "unavailable" {
		t.Fatal(unproven, err)
	}
	ci.AppSlug, ci.SuiteStatus, ci.SuiteConclusion = "fixture-ci", "completed", "success"

	// An observed successful check for another acceptance publication cannot
	// replace the marker bound to this Run/base/policy's approved publication.
	provider.observed.ExternalID = "another-publication"
	request.CommandID = "wrong-acceptance"
	wrong, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || wrong.RequirementsSatisfied || wrong.Entries[0].Status != "mismatch" {
		t.Fatal(wrong, err)
	}
}

type rejectCheckCoverageEvent struct{ ports.StateStore }
type rejectCheckCoverageTx struct{ ports.StateTx }

func (s rejectCheckCoverageEvent) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectCheckCoverageTx{tx}) })
}
func (t rejectCheckCoverageTx) AppendEvent(ctx context.Context, e domain.Event) error {
	if e.Kind == "checks.observed" {
		return errors.New("event storage unavailable")
	}
	return t.StateTx.AppendEvent(ctx, e)
}
func TestPolicyCheckCoverageStorageFailureCannotReturnAReceipt(t *testing.T) {
	state, fs, _, provider, _, run, publish := acceptanceFixture(t)
	reader := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{}}
	failing := testService(rejectCheckCoverageEvent{state}, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(reader))
	request := domain.CheckCoverageCommand(publish)
	request.CommandID = "failed-observation-save"
	if r, err := failing.ObserveRequiredChecks(t.Context(), run.ID, "owner", request); err == nil || r.Sequence != 0 {
		t.Fatal(r, err)
	}
	if _, err := failing.ReadRequiredCheckObservation(t.Context(), run.ID, "owner", request.CommandID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("partial receipt survived rollback", err)
	}
	healthy := testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(reader))
	if r, err := healthy.ObserveRequiredChecks(t.Context(), run.ID, "owner", request); err != nil || r.Sequence <= 0 || reader.calls != 2 || provider.writes != 0 {
		t.Fatal(r, err, reader.calls, provider.writes)
	}
}

func TestPolicyCheckCoveragePreservesFactsWhenPolicyChangesDuringRead(t *testing.T) {
	state, fs, svc, provider, _, run, publish := acceptanceFixture(t)
	ctx := t.Context()
	if _, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", publish); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewAcceptanceDriver(svc).Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	provider.observed.AppSlug = "fixture-acceptance"
	reader := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed}}
	reader.beforeRead = func() {
		reader.beforeRead = nil
		p, err := svc.ReadIntegrationPolicy(ctx, "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
		if err != nil {
			t.Fatal(err)
		}
		c := p.Command
		c.CommandID, c.ExpectedRevision, c.Definition.RequestedBaselineMode = "changed-during-read", p.Revision, "manual"
		if _, err := svc.SetIntegrationPolicy(ctx, "owner", c); err != nil {
			t.Fatal(err)
		}
	}
	readerService := testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(reader))
	request := domain.CheckCoverageCommand(publish)
	request.CommandID = "read-changing-policy"
	r, err := readerService.ObserveRequiredChecks(ctx, run.ID, "owner", request)
	if err != nil || r.BasisCurrent || r.RequirementsSatisfied || r.Policy.Revision != publish.PolicyRevision || len(r.Entries) != 1 || r.Entries[0].Observation == nil {
		t.Fatal("policy drift lost facts or became current acceptance", r, err)
	}
	stored, err := readerService.ReadRequiredCheckObservation(ctx, run.ID, "owner", request.CommandID)
	if err != nil || !reflect.DeepEqual(stored, r) {
		t.Fatal(stored, err)
	}
}
