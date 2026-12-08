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

type prManagementFixture struct {
	creates, finds, reads int
	loseResponse          bool
	observed              *domain.PRObservation
	request               domain.PRDraftRequest
	beforeRead            func()
}

func (p *prManagementFixture) CreateDraft(_ context.Context, r domain.PRDraftRequest) (domain.PRCreateResult, error) {
	p.creates++
	p.request = r
	o := domain.PRObservation{Repository: r.Lookup.Repository, ID: "91", Number: 7, URL: "https://github.com/fixture/project/pull/7", State: domain.PROpen, Draft: true, HeadRepositoryID: "42", HeadRef: r.Lookup.HeadRef(), HeadOID: r.HeadOID, BaseRef: r.Lookup.BaseRef, BaseOID: r.HeadOID, Mergeability: domain.PRMergeUnknown, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "2026-03-10"}
	p.observed = &o
	if p.loseResponse {
		return domain.PRCreateResult{}, errors.New("reply lost after create")
	}
	return domain.PRCreateResult{Observation: o}, nil
}
func (p *prManagementFixture) FindPR(_ context.Context, _ domain.PRLookupRequest) (*domain.PRObservation, error) {
	p.finds++
	if p.beforeRead != nil {
		p.beforeRead()
	}
	if p.observed == nil {
		return nil, nil
	}
	copy := *p.observed
	return &copy, nil
}
func (p *prManagementFixture) ReadPR(_ context.Context, _ domain.PRReadRequest) (domain.PRObservation, error) {
	p.reads++
	if p.beforeRead != nil {
		p.beforeRead()
	}
	if p.observed == nil {
		return domain.PRObservation{}, domain.ErrEvidenceUnavailable
	}
	return *p.observed, nil
}
func prCreationFixture(t *testing.T, p *prManagementFixture) (*sqlite.Store, *evidencefs.Store, *kernel.Service, domain.Run, domain.PRCreateCommand) {
	t.Helper()
	state, fs, _, run, oid := validatedIntegrationRun(t)
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithSyncRemoteInspector(&syncAdapter{}), kernel.WithPRManagement(p))
	if _, err := svc.RegisterSyncRemote(t.Context(), "owner", domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://github.com/fixture/project.git", StableRef: "refs/heads/main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterPRRepository(t.Context(), "owner", domain.PRRepositoryRegistration{ProjectID: "p", RemoteID: "origin", Repository: domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}}); err != nil {
		t.Fatal(err)
	}
	return state, fs, svc, run, domain.PRCreateCommand{CommandID: "create-once", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Title: "Approved candidate", Body: "Reviewed request and verification", Reason: "approve this draft only"}
}
func TestPRCreationApprovalSurvivesReplyLossWithoutRepeatingWrite(t *testing.T) {
	adapter := &prManagementFixture{loseResponse: true}
	state, fs, svc, run, command := prCreationFixture(t, adapter)
	ctx := t.Context()
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestPRCreation(ctx, run.ID, "foreign", command); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	stale := command
	stale.ExpectedRunVersion--
	if _, err := svc.RequestPRCreation(ctx, run.ID, "owner", stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	intent, err := svc.RequestPRCreation(ctx, run.ID, "owner", command)
	if err != nil || intent.Status != "pending" || adapter.creates != 0 {
		t.Fatal(intent, err)
	}
	if same, err := svc.RequestPRCreation(ctx, run.ID, "owner", command); err != nil || !reflect.DeepEqual(same, intent) {
		t.Fatal(same, err)
	}
	changed := command
	changed.Body = "unapproved change"
	if _, err := svc.RequestPRCreation(ctx, run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	driver := kernel.NewPRCreationDriver(svc)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	unknown, err := svc.ReadPRCreation(ctx, run.ID, "owner")
	if err != nil || unknown.Status != "unknown" || adapter.creates != 1 || adapter.request.HeadOID != command.CandidateOID || adapter.request.Title != command.Title || adapter.request.Body != command.Body {
		t.Fatal(unknown, err, adapter)
	}
	for range 3 {
		if err := driver.Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if adapter.creates != 1 || adapter.finds != 0 || adapter.reads != 0 {
		t.Fatal("polling repeated external work", adapter)
	}
	if _, err := svc.CancelPRCreation(ctx, run.ID, "owner", run.Version); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled already dispatched write", err)
	}
	// Rebuilding the service/driver is a new recovery lifetime, not another POST.
	recovered := testService(state, kernel.WithEvidence(fs), kernel.WithPRManagement(adapter))
	if err := kernel.NewPRCreationDriver(recovered).Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	done, err := svc.ReadPRCreation(ctx, run.ID, "owner")
	if err != nil || done.Status != "succeeded" || done.Observation == nil || done.Observation.Number != 7 || adapter.creates != 1 || adapter.finds != 1 {
		t.Fatal(done, err, adapter)
	}
	history, err := svc.PRHistory(ctx, run.ID, "owner", 0)
	if err != nil || history.Link.PRID != "91" || history.Link.Candidate.Target.Commit.OID != command.CandidateOID || len(history.Observations) != 1 {
		t.Fatal("creation lost candidate/PR linkage", history, err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(current, run) {
		t.Fatal("creation rewrote original goal", current, err)
	}
	after, err := state.ReadBudget(ctx, run.ID)
	if err != nil || after != before {
		t.Fatal("management created model calls", before, after, err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 3 {
		t.Fatal(attempts, err)
	}
	if _, err := svc.ReadPRCreation(ctx, run.ID, "foreign"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
}
func TestPRCreationStopsCancelledAndStaleApprovalsBeforeDispatch(t *testing.T) {
	for _, mode := range []string{"cancel", "stale"} {
		t.Run(mode, func(t *testing.T) {
			adapter := &prManagementFixture{}
			state, _, svc, run, command := prCreationFixture(t, adapter)
			ctx := t.Context()
			intent, err := svc.RequestPRCreation(ctx, run.ID, "owner", command)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "cancel" {
				if _, err := svc.CancelPRCreation(ctx, run.ID, "owner", run.Version); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "cli", ExternalKey: "follow-up", Text: "bounded follow-up", Goal: domain.GoalAnswer, BudgetParent: &domain.BudgetParent{RunID: run.ID, ExpectedVersion: run.Version, Reason: "original goal"}}); err != nil {
					t.Fatal(err)
				}
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{PRCreation: kernel.NewPRCreationDriver(svc), Finalization: kernel.NewFinalizationDriver(svc, nil)})
			for range 2 {
				complete, err := driver.Advance(ctx, run.ID, false)
				if err != nil || !complete {
					t.Fatal("settled approval blocked finalization", complete, err)
				}
			}
			var effect domain.Effect
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				var err error
				effect, err = tx.ReadEffect(ctx, intent.EffectID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			got, err := svc.ReadPRCreation(ctx, run.ID, "owner")
			expected := "cancelled"
			if mode == "stale" {
				expected = "failed"
			}
			if err != nil || got.Status != expected || effect.ExecutionTries != 0 || adapter.creates != 0 || adapter.finds != 0 {
				t.Fatal(got, effect, err, adapter)
			}
			if mode == "stale" && got.FailureCode != "approval_stale" {
				t.Fatal(got)
			}
		})
	}
}
func TestPRCreationObservationReceiptLossKeepsOneReadBudget(t *testing.T) {
	adapter := &prManagementFixture{loseResponse: true}
	state, fs, svc, run, command := prCreationFixture(t, adapter)
	ctx := t.Context()
	if _, err := svc.RequestPRCreation(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewPRCreationDriver(svc).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	failing := testService(rejectPRCreationResult{state}, kernel.WithEvidence(fs), kernel.WithPRManagement(adapter))
	driver := kernel.NewPRCreationDriver(failing)
	if err := driver.Advance(ctx, run.ID, true); err == nil {
		t.Fatal("failed record acknowledged")
	}
	for range 2 {
		if err := driver.Advance(ctx, run.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.ReadPRCreation(ctx, run.ID, "owner")
	if err != nil || got.Status != "unknown" || !got.ObservationActive || adapter.finds != 1 || adapter.creates != 1 {
		t.Fatal(got, err, adapter)
	}
	if _, err := svc.PRHistory(ctx, run.ID, "owner", 0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("partial success link survived rollback", err)
	}
	if _, err := svc.RequestPRCreationObservation(ctx, run.ID, "owner", domain.ReobserveCommand{CommandID: "in-flight", ExpectedRunVersion: run.Version, Reason: "read again"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("in-flight permit overwritten", err)
	}
	if err := kernel.NewPRCreationDriver(svc).Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err = svc.ReadPRCreation(ctx, run.ID, "owner")
	if err != nil || got.Status != "succeeded" || got.ObservationActive || adapter.finds != 2 || adapter.creates != 1 {
		t.Fatal(got, err, adapter)
	}
}

type rejectPRCreationResult struct{ ports.StateStore }
type rejectPRCreationResultTx struct{ ports.StateTx }

func (s rejectPRCreationResult) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectPRCreationResultTx{tx}) })
}
func (t rejectPRCreationResultTx) WriteManagedEffect(ctx context.Context, e domain.Effect, from string) error {
	if e.Kind == "create_pr" && e.State == "succeeded" {
		return errors.New("result record unavailable")
	}
	return t.StateTx.WriteManagedEffect(ctx, e, from)
}

func TestPRCreationPublicControlAndOneShotObservation(t *testing.T) {
	adapter := &prManagementFixture{loseResponse: true}
	_, _, svc, run, command := prCreationFixture(t, adapter)
	ctx := t.Context()
	wakes := 0
	common := api.NewManaged(svc, func() { wakes++ })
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
	request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, PRCreate: &command}
	if _, err := common.Control(ctx, "create_pr", request, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := common.Control(ctx, "status", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed payload", err)
	}
	if response, err := client.Control(ctx, "create_pr", request); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	if wakes != 1 || adapter.creates != 0 {
		t.Fatal("approval did not queue exactly once", wakes, adapter)
	}
	driver := kernel.NewPRCreationDriver(svc)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("missing lost response")
	}
	observed := adapter.observed
	adapter.observed = nil
	if err := driver.Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := driver.Advance(ctx, run.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	if adapter.finds != 1 || adapter.creates != 1 {
		t.Fatal(adapter)
	}
	commandRead := domain.ReobserveCommand{CommandID: "one-extra-read", ExpectedRunVersion: run.Version, Reason: "remote result now available"}
	readRequest := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Reobserve: &commandRead}
	if response, err := client.Control(ctx, "observe_pr_creation", readRequest); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	adapter.beforeRead = func() {
		next := commandRead
		next.CommandID = "cannot-overlap"
		if _, err := svc.RequestPRCreationObservation(ctx, run.ID, "owner", next); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("overlap", err)
		}
	}
	adapter.observed = observed
	if err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	if response, err := client.Control(ctx, "observe_pr_creation", readRequest); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	if err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	if adapter.finds != 2 || adapter.creates != 1 {
		t.Fatal("receipt replay reissued work", adapter)
	}
	response, err := client.Control(ctx, "pr_creation_status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var result domain.PRCreation
	if err := domain.DecodeStrict(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Status != "succeeded" || result.ObservationActive || result.ObservationPending() {
		t.Fatal(result)
	}
	if response, err := client.Control(ctx, "cancel_pr_creation", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Version: run.Version}); err != nil || response.Error == nil {
		t.Fatal("cancelled dispatched action", response, err)
	}
}

func TestPRCreationClaimStorageFailureNeverDispatches(t *testing.T) {
	adapter := &prManagementFixture{}
	state, fs, svc, run, command := prCreationFixture(t, adapter)
	if _, err := svc.RequestPRCreation(t.Context(), run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	broken := testService(rejectPRCreationClaim{state}, kernel.WithEvidence(fs), kernel.WithPRManagement(adapter))
	if err := kernel.NewPRCreationDriver(broken).Advance(t.Context(), run.ID, false); err == nil {
		t.Fatal("claim failure hidden")
	}
	if adapter.creates != 0 || adapter.finds != 0 || adapter.reads != 0 {
		t.Fatal("external call without durable execution right", adapter)
	}
	got, err := svc.ReadPRCreation(t.Context(), run.ID, "owner")
	if err != nil || got.Status != "pending" {
		t.Fatal(got, err)
	}
	if err := kernel.NewPRCreationDriver(svc).Advance(t.Context(), run.ID, false); err != nil {
		t.Fatal(err)
	}
	got, err = svc.ReadPRCreation(t.Context(), run.ID, "owner")
	if err != nil || got.Status != "succeeded" || adapter.creates != 1 {
		t.Fatal(got, err, adapter)
	}
}

type rejectPRCreationClaim struct{ ports.StateStore }
type rejectPRCreationClaimTx struct{ ports.StateTx }

func (s rejectPRCreationClaim) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectPRCreationClaimTx{tx}) })
}
func (t rejectPRCreationClaimTx) WriteManagedEffect(ctx context.Context, e domain.Effect, from string) error {
	if e.Kind == "create_pr" && e.State == "executing" {
		return errors.New("execution claim unavailable")
	}
	return t.StateTx.WriteManagedEffect(ctx, e, from)
}
