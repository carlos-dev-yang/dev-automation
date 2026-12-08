package integration_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

type acceptanceProvider struct {
	prReaderFixture
	writes, reads int
	lose          bool
	published     domain.RemoteCheckPublishRequest
	observed      *domain.RemoteCheckObservation
	beforePublish func()
	afterPublish  func(*domain.RemoteCheckObservation)
}

func (p *acceptanceProvider) PublishCheck(_ context.Context, r domain.RemoteCheckPublishRequest) (domain.RemoteCheckPublishResult, error) {
	p.writes++
	p.published = r
	if p.beforePublish != nil {
		p.beforePublish()
	}
	now := time.Now().UnixMilli()
	p.observed = &domain.RemoteCheckObservation{Repository: r.Repository, ID: 81, SuiteID: 82, AppID: r.AppID, Name: r.Name, HeadOID: r.HeadOID, ExternalID: r.ExternalID, Status: "completed", Conclusion: r.Conclusion, CompletedAt: now, SuiteStatus: "completed", SuiteConclusion: "success", SuiteUpdatedAt: now, ObservedAt: now, ProviderVersion: "fixture"}
	if p.afterPublish != nil {
		p.afterPublish(p.observed)
	}
	if p.lose {
		return domain.RemoteCheckPublishResult{}, errors.New("response lost")
	}
	return domain.RemoteCheckPublishResult{CheckID: 81, Observation: p.observed}, nil
}
func (p *acceptanceProvider) ReadCheck(_ context.Context, r domain.RemoteCheckRequest) (domain.RemoteCheckObservation, error) {
	p.reads++
	if p.observed == nil || r.ID != p.observed.ID || r.Repository != p.observed.Repository {
		return domain.RemoteCheckObservation{}, domain.ErrNotFound
	}
	return *p.observed, nil
}
func (p *acceptanceProvider) FindCheck(_ context.Context, r domain.RemoteCheckLookupRequest) (*domain.RemoteCheckObservation, error) {
	p.reads++
	if p.observed == nil {
		return nil, nil
	}
	if r.ExternalID != p.observed.ExternalID || r.HeadOID != p.observed.HeadOID || r.AppID != p.observed.AppID || r.Name != p.observed.Name || r.Repository != p.observed.Repository {
		return nil, domain.ErrConflict
	}
	return p.observed, nil
}

type acceptanceInspector struct {
	calls  int
	reject bool
}

func (i *acceptanceInspector) InspectCandidateIntegration(_ context.Context, r domain.CandidateIntegrationRequest) (domain.CandidateIntegrationObservation, error) {
	i.calls++
	if i.reject {
		return domain.CandidateIntegrationObservation{}, domain.ErrConflict
	}
	return domain.CandidateIntegrationObservation{ProjectID: r.Project.ID, RepoID: r.Project.RepoID, HeadOID: r.HeadOID, BaseOID: r.BaseOID, TargetOID: r.HeadOID, TreeOID: strings.Repeat("d", 40), Relation: "head_contains_base", ObservedAt: time.Now().UnixMilli()}, nil
}
func acceptanceFixture(t *testing.T) (*sqlite.Store, *evidencefs.Store, *kernel.Service, *acceptanceProvider, *acceptanceInspector, domain.Run, domain.AcceptancePublishCommand) {
	t.Helper()
	return acceptanceFixtureWithLink(t, true)
}
func acceptanceFixtureWithLink(t *testing.T, link bool) (*sqlite.Store, *evidencefs.Store, *kernel.Service, *acceptanceProvider, *acceptanceInspector, domain.Run, domain.AcceptancePublishCommand) {
	t.Helper()
	state, fs, _, run, oid := validatedIntegrationRun(t)
	provider := &acceptanceProvider{prReaderFixture: prReaderFixture{observation: domain.PRObservation{Repository: domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}, ID: "91", Number: 7, URL: "https://github.com/fixture/project/pull/7", State: domain.PROpen, Draft: true, HeadRepositoryID: "42", HeadRef: "codex/" + string(run.ID), HeadOID: oid, BaseRef: "main", BaseOID: strings.Repeat("b", 40), Mergeability: domain.PRMergePossible, TestMergeOID: strings.Repeat("c", 40), ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}}
	inspector := &acceptanceInspector{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(&syncAdapter{}), kernel.WithPRReader(provider), kernel.WithAcceptancePublisher(provider, inspector))
	ctx := t.Context()
	if _, err := svc.RegisterSyncRemote(ctx, "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://github.com/fixture/project.git", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterPRRepository(ctx, "owner", domain.PRRepositoryRegistration{ProjectID: "p", RemoteID: "origin", Repository: provider.observation.Repository}); err != nil {
		t.Fatal(err)
	}
	if link {
		if _, err := svc.ObservePR(ctx, run.ID, "owner", domain.PRObserveCommand{CommandID: "link", ExpectedRunVersion: run.Version, RemoteID: "origin", Number: 7, Reason: "link exact candidate"}); err != nil {
			t.Fatal(err)
		}
	}
	check := domain.TrustedCheck{Name: "harness/acceptance", AppID: 19}
	policy, err := svc.SetIntegrationPolicy(ctx, "owner", domain.IntegrationPolicyCommand{CommandID: "policy", ProjectID: "p", RemoteID: "origin", Definition: domain.IntegrationPolicyDefinition{RequestedBaselineMode: "enforced", ApprovalPolicy: "owner_exact_candidate", MergeStrategy: "merge", AcceptanceCheck: &check, RequiredChecks: []domain.TrustedCheck{check}}, Reason: "desired policy, not enforcement proof"})
	if err != nil {
		t.Fatal(err)
	}
	command := domain.AcceptancePublishCommand{CommandID: "publish", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, BaseOID: provider.observation.BaseOID, PolicyRevision: policy.Revision, PolicyHash: policy.Hash, Reason: "approve exact acceptance report"}
	return state, fs, svc, provider, inspector, run, command
}

func TestAcceptancePublicationBindsEvidenceAndRecoversWithoutRepeatingWrite(t *testing.T) {
	state, _, svc, provider, inspector, run, cmd := acceptanceFixture(t)
	ctx := t.Context()
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestAcceptancePublication(ctx, run.ID, "foreign", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	altered := cmd
	altered.PolicyHash = strings.Repeat("0", 64)
	if _, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", altered); err == nil {
		t.Fatal("unapproved policy accepted")
	}
	intent, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", cmd)
	if err != nil || intent.Status != "pending" || provider.writes != 0 {
		t.Fatal(intent, err)
	}
	provider.lose = true
	driver := kernel.NewAcceptanceDriver(svc)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	current, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
	if err != nil || current.Status != "unknown" || current.Integration == nil || current.PR == nil || provider.writes != 1 || inspector.calls != 1 {
		t.Fatal(current, err, provider, inspector)
	}
	if provider.published.HeadOID != cmd.CandidateOID || provider.published.AppID != 19 || provider.published.Name != "harness/acceptance" || provider.published.Conclusion != "success" || provider.published.ExternalID == "" {
		t.Fatal(provider.published)
	}
	for range 3 {
		if err := driver.Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if provider.writes != 1 || provider.reads != 0 {
		t.Fatal("polling spent another action", provider)
	}
	if _, err := svc.RequestAcceptanceObservation(ctx, run.ID, "owner", domain.ReobserveCommand{CommandID: "recover", ExpectedRunVersion: run.Version, Reason: "observe prior publication"}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	recovered, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
	if err != nil || recovered.Status != "succeeded" || recovered.Result.Observation == nil || provider.writes != 1 || provider.reads != 1 {
		t.Fatal(recovered, err)
	}
	replay, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", cmd)
	if err != nil || !reflect.DeepEqual(replay, recovered) {
		t.Fatal(replay, err)
	}
	after, err := state.ReadBudget(ctx, run.ID)
	if err != nil || after != before {
		t.Fatal(before, after, err)
	}
	actual, err := state.ReadRun(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(actual, run) {
		t.Fatal("publication rewrote goal or claimed merge", actual, err)
	}
}

func TestAcceptancePublicationStopsBeforeWriteWhenApprovedInputsChange(t *testing.T) {
	for _, scenario := range []string{"cancelled", "policy_changed", "policy_changed_during_preflight", "head_changed", "base_changed", "base_not_in_candidate", "evidence_missing"} {
		t.Run(scenario, func(t *testing.T) {
			state, fs, svc, provider, inspector, run, cmd := acceptanceFixture(t)
			ctx := t.Context()
			intent, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", cmd)
			if err != nil {
				t.Fatal(err)
			}
			want := "failed"
			switch scenario {
			case "cancelled":
				if _, err := svc.CancelAcceptancePublication(ctx, run.ID, "owner", run.Version); err != nil {
					t.Fatal(err)
				}
				want = "cancelled"
			case "policy_changed", "policy_changed_during_preflight":
				policy := intent.Policy.Command
				policy.CommandID = "new-policy"
				policy.ExpectedRevision = intent.Policy.Revision
				policy.Definition.RequestedBaselineMode = "manual"
				change := func() {
					if _, err := svc.SetIntegrationPolicy(ctx, "owner", policy); err != nil {
						t.Fatal(err)
					}
				}
				if scenario == "policy_changed" {
					change()
				} else {
					provider.beforeReturn = change
				}
			case "head_changed":
				provider.observation.HeadOID = strings.Repeat("e", 40)
			case "base_changed":
				provider.observation.BaseOID = strings.Repeat("e", 40)
			case "base_not_in_candidate":
				inspector.reject = true
			case "evidence_missing":
				svc = testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: intent.Candidate.Manifest.ID}), kernel.WithAcceptancePublisher(provider, inspector))
			}
			driver := kernel.NewAcceptanceDriver(svc)
			_ = driver.Advance(ctx, run.ID, false)
			got, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
			if err != nil || got.Status != want || provider.writes != 0 {
				t.Fatal("invalid input published acceptance", got, err, provider)
			}
			if (scenario == "head_changed" || scenario == "base_changed") && (got.PR == nil || got.PR.HeadOID != provider.observation.HeadOID || got.PR.BaseOID != provider.observation.BaseOID) {
				t.Fatal("rejected PR facts lost", got)
			}
			if scenario == "policy_changed_during_preflight" && (got.PR == nil || got.Integration == nil || !got.PR.Valid() || !got.Integration.Valid() || got.PR.BaseOID != cmd.BaseOID || got.Integration.HeadOID != cmd.CandidateOID || got.FailureCode != "approval_stale" || got.Policy.Revision != cmd.PolicyRevision) {
				t.Fatal("stale approval lost observed facts or rewrote authorization")
			}
			for range 2 {
				if err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			if provider.writes != 0 {
				t.Fatal("failed action retried", provider)
			}
		})
	}
}

type rejectAcceptanceStore struct {
	ports.StateStore
	state string
}
type rejectAcceptanceTx struct {
	ports.StateTx
	state string
}

func (s rejectAcceptanceStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectAcceptanceTx{tx, s.state}) })
}
func (t rejectAcceptanceTx) WriteManagedEffect(ctx context.Context, e domain.Effect, from string) error {
	if e.Kind == "publish_acceptance" && e.State == t.state {
		return errors.New("acceptance record storage unavailable")
	}
	return t.StateTx.WriteManagedEffect(ctx, e, from)
}
func TestAcceptancePublicControlAndDispatchKeepDurableWriteAuthority(t *testing.T) {
	for _, fail := range []string{"executing", "succeeded"} {
		t.Run(fail, func(t *testing.T) {
			state, fs, svc, provider, inspector, run, cmd := acceptanceFixture(t)
			ctx := t.Context()
			common := api.NewManaged(svc, nil)
			auth, err := protocol.OperatorAuth("owner", strings.Repeat("p", 32))
			if err != nil {
				t.Fatal(err)
			}
			handler, err := protocol.NewHandler(common, auth)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(handler)
			defer server.Close()
			client, err := protocol.NewClient(server.URL, strings.Repeat("p", 32))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Acceptance: &cmd}
			if _, err := common.Control(ctx, "publish_acceptance", request, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
				t.Fatal(err)
			}
			if _, err := common.Control(ctx, "status", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
				t.Fatal("mixed command accepted", err)
			}
			if response, err := client.Control(ctx, "publish_acceptance", request); err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
			// Retired Runs remain discoverable for their new post-validation action.
			if _, err := kernel.NewFinalizationDriver(svc, nil).Advance(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			ids, err := state.DispatchRuns(ctx, "", 10)
			if err != nil || len(ids) != 1 || ids[0] != run.ID {
				t.Fatal(ids, err)
			}
			failing := testService(rejectAcceptanceStore{StateStore: state, state: fail}, kernel.WithEvidence(fs), kernel.WithAcceptancePublisher(provider, inspector))
			if err := kernel.NewAcceptanceDriver(failing).Advance(ctx, run.ID, false); err == nil {
				t.Fatal("failed tx hidden")
			}
			expected := 0
			if fail == "succeeded" {
				expected = 1
			}
			if provider.writes != expected {
				t.Fatal("write preceded durable claim", provider.writes, expected)
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Acceptance: kernel.NewAcceptanceDriver(svc), Finalization: kernel.NewFinalizationDriver(svc, nil)})
			if _, err := driver.Advance(ctx, run.ID, fail == "succeeded"); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if _, err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			response, err := client.Control(ctx, "acceptance_status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID})
			if err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
			var action domain.AcceptancePublication
			raw, err := domain.EncodeStrict(response.Result)
			if err != nil {
				t.Fatal(err)
			}
			if err := domain.DecodeStrict(raw, &action); err != nil || action.Status != "succeeded" || provider.writes != 1 {
				t.Fatal(action, err, provider)
			}
		})
	}
}

func TestAcceptancePublicationLostObservationSaveConsumesReadPermit(t *testing.T) {
	state, fs, svc, provider, inspector, run, cmd := acceptanceFixture(t)
	ctx := t.Context()
	if _, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	provider.lose = true
	if err := kernel.NewAcceptanceDriver(svc).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost write response hidden")
	}
	failing := testService(rejectAcceptanceStore{StateStore: state, state: "succeeded"}, kernel.WithEvidence(fs), kernel.WithAcceptancePublisher(provider, inspector))
	driver := kernel.NewAcceptanceDriver(failing)
	if err := driver.Advance(ctx, run.ID, true); err == nil {
		t.Fatal("lost observation save hidden")
	}
	for range 3 {
		if err := driver.Advance(ctx, run.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	current, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
	if err != nil || current.Status != "unknown" || !current.ObservationActive || provider.writes != 1 || provider.reads != 1 {
		t.Fatal("lost save repeated external effects", current, err, provider)
	}
	// A fresh dispatcher lifetime has one read opportunity, never another POST.
	if err := kernel.NewAcceptanceDriver(svc).Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	current, err = svc.ReadAcceptancePublication(ctx, run.ID, "owner")
	if err != nil || current.Status != "succeeded" || current.ObservationActive || provider.writes != 1 || provider.reads != 2 {
		t.Fatal(current, err, provider)
	}
}

func TestAcceptanceOptionalSuiteFailureDoesNotHideApprovedPublication(t *testing.T) {
	for _, pending := range []bool{false, true} {
		name := "completed_suite"
		if pending {
			name = "rerequest_then_completed_suite"
		}
		t.Run(name, func(t *testing.T) {
			state, fs, svc, provider, _, run, command := acceptanceFixture(t)
			ctx := t.Context()
			provider.afterPublish = func(o *domain.RemoteCheckObservation) {
				o.AppSlug = "fixture-acceptance"
				o.SuiteConclusion = "failure"
				if pending {
					o.SuiteStatus, o.SuiteConclusion = "queued", ""
				}
			}
			if _, err := svc.RequestAcceptancePublication(ctx, run.ID, "owner", command); err != nil {
				t.Fatal(err)
			}
			driver := kernel.NewAcceptanceDriver(svc)
			if err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal(err)
			}
			if pending {
				record, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
				if err != nil || record.Status != "unknown" || provider.writes != 1 {
					t.Fatal(record, err)
				}
				provider.observed.SuiteStatus, provider.observed.SuiteConclusion = "completed", "failure"
				if _, err := svc.RequestAcceptanceObservation(ctx, run.ID, "owner", domain.ReobserveCommand{CommandID: "completed-suite", ExpectedRunVersion: run.Version, Reason: "observe completed suite without republishing"}); err != nil {
					t.Fatal(err)
				}
				if err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			record, err := svc.ReadAcceptancePublication(ctx, run.ID, "owner")
			if err != nil || record.Status != "succeeded" || record.Result.Observation == nil || record.Result.Observation.SuiteConclusion != "failure" || provider.writes != 1 {
				t.Fatal(record, err)
			}
			if pending && provider.reads != 1 || !pending && provider.reads != 0 {
				t.Fatal("unexpected recovery reads", provider.reads)
			}
			reader := &coverageReader{checks: map[string]*domain.RemoteCheckObservation{"harness/acceptance": provider.observed}}
			svc = testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithCheckCoverageReader(reader))
			request := domain.CheckCoverageCommand(command)
			request.CommandID = "own-acceptance-coverage"
			receipt, err := svc.ObserveRequiredChecks(ctx, run.ID, "owner", request)
			if err != nil || !receipt.RequirementsSatisfied || receipt.AcceptanceCheckID != record.Result.CheckID || receipt.AcceptanceExternalID != provider.published.ExternalID || provider.writes != 1 {
				t.Fatal(receipt, err)
			}
		})
	}
}
