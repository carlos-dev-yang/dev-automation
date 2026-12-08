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

type prReaderFixture struct {
	observation  domain.PRObservation
	calls        int
	beforeReturn func()
	err          error
}

func (p *prReaderFixture) ReadPR(_ context.Context, r domain.PRReadRequest) (domain.PRObservation, error) {
	p.calls++
	if p.beforeReturn != nil {
		p.beforeReturn()
	}
	if p.err != nil {
		return domain.PRObservation{}, p.err
	}
	result := p.observation
	result.Repository = r.Repository
	result.Number = r.Number
	return result, nil
}
func TestPRObservationBindsCandidateAndPreservesLaterFactsWithoutPublishing(t *testing.T) {
	state, fs, _, run, oid := validatedIntegrationRun(t)
	ctx := t.Context()
	effectsBefore, err := state.RunEffects(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	reader := &prReaderFixture{observation: domain.PRObservation{ID: "91", URL: "https://github.com/fixture/project/pull/7", State: domain.PROpen, HeadRepositoryID: "42", HeadRef: "codex/" + string(run.ID), HeadOID: oid, BaseRef: "main", BaseOID: strings.Repeat("b", 40), Mergeability: domain.PRMergePossible, TestMergeOID: strings.Repeat("c", 40), ObservedAt: time.Now().UnixMilli(), ProviderVersion: "2026-03-10"}}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner", "other"}), kernel.WithSyncRemoteInspector(&syncAdapter{}), kernel.WithPRReader(reader))
	remote := domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://github.com/fixture/project.git", StableRef: "refs/heads/main"}
	if _, err := svc.RegisterSyncRemote(ctx, "owner", remote); err != nil {
		t.Fatal(err)
	}
	registration := domain.PRRepositoryRegistration{ProjectID: "p", RemoteID: "origin", Repository: domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}}
	if _, err := svc.RegisterPRRepository(ctx, "other", registration); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	badRegistration := registration
	badRegistration.Repository.Name = "other"
	if _, err := svc.RegisterPRRepository(ctx, "owner", badRegistration); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("registered PR provider for a different remote", err)
	}
	registered, err := svc.RegisterPRRepository(ctx, "owner", registration)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := svc.RegisterPRRepository(ctx, "owner", registration); err != nil || again != registered {
		t.Fatal("registration replay changed identity", again, err)
	}
	badRegistration = registration
	badRegistration.Repository.ID = "43"
	if _, err := svc.RegisterPRRepository(ctx, "owner", badRegistration); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("rebound repository ID", err)
	}
	command := domain.PRObserveCommand{CommandID: "read-open", ExpectedRunVersion: run.Version, RemoteID: "origin", Number: 7, Reason: "link known PR to validated work"}
	for _, mode := range []string{"foreign", "stale", "missing_registration", "wrong_head", "wrong_base", "fork_head", "incomplete_merge"} {
		t.Run(mode, func(t *testing.T) {
			actor := "owner"
			request := command
			original := reader.observation
			calls := reader.calls
			switch mode {
			case "foreign":
				actor = "other"
			case "stale":
				request.ExpectedRunVersion--
			case "missing_registration":
				request.RemoteID = "other"
			case "wrong_head":
				reader.observation.HeadOID = strings.Repeat("d", 40)
			case "wrong_base":
				reader.observation.BaseRef = "other"
			case "fork_head":
				reader.observation.HeadRepositoryID = "99"
			case "incomplete_merge":
				reader.observation.State = domain.PRMerged
			}
			if _, err := svc.ObservePR(ctx, run.ID, actor, request); err == nil {
				t.Fatal("bound unrelated/unapproved PR")
			}
			if (mode == "foreign" || mode == "stale" || mode == "missing_registration") && reader.calls != calls {
				t.Fatal("unauthorized read reached provider")
			}
			reader.observation = original
		})
	}
	broken := testService(rejectPRObservation{state}, kernel.WithEvidence(fs), kernel.WithPRReader(reader))
	if _, err := broken.ObservePR(ctx, run.ID, "owner", command); err == nil {
		t.Fatal("receipt failure acknowledged")
	}
	if _, err := svc.PRHistory(ctx, run.ID, "owner", 0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("partial link survived rollback", err)
	}
	// The provider read is outside SQL; a version change during it must not bind.
	reader.beforeReturn = func() {
		if err := state.Transact(ctx, func(tx ports.StateTx) error {
			current, err := tx.ReadRun(ctx, run.ID)
			if err != nil {
				return err
			}
			return tx.CASRun(ctx, current, current.Version)
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.ObservePR(ctx, run.ID, "owner", command); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("read race bound stale candidate approval", err)
	}
	reader.beforeReturn = nil
	run, err = state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	command.ExpectedRunVersion = run.Version
	common := api.NewManaged(svc, nil, api.WithAdministration(fs, "/fixture/workspaces"))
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
	adminRequest := api.AdminRequest{SchemaVersion: "v2", PRRepository: &registration}
	if response, err := client.Admin(ctx, "register-pr-repository", adminRequest); err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, PRObserve: &command}
	for _, action := range []string{"observe_pr", "pr_history"} {
		if _, err := common.Control(ctx, action, request, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal(err)
		}
	}
	if _, err := common.Control(ctx, "status", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("PR command mixed with status", err)
	}
	response, err := client.Control(ctx, "observe_pr", request)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	var first domain.PRObservationReceipt
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.DecodeStrict(raw, &first); err != nil {
		t.Fatal(err)
	}

	if !first.HeadMatchesCandidate || !first.BaseMatchesTarget || first.Observation.ResultingOID != "" {
		t.Fatal(first, err)
	}
	calls := reader.calls
	if duplicate, err := svc.ObservePR(ctx, run.ID, "owner", command); err != nil || !reflect.DeepEqual(first, duplicate) || reader.calls != calls {
		t.Fatal("receipt replay re-read provider", duplicate, err)
	}
	changed := command
	changed.Number = 8
	if _, err := svc.ObservePR(ctx, run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) || reader.calls != calls {
		t.Fatal("command ID reused", err)
	}
	// Remote head/base drift is historical evidence, never a rewrite of the candidate.
	reader.observation.HeadOID = strings.Repeat("d", 40)
	reader.observation.BaseRef = "other"
	command.CommandID = "read-drift"
	drift, err := svc.ObservePR(ctx, run.ID, "owner", command)
	if err != nil || drift.HeadMatchesCandidate || drift.BaseMatchesTarget {
		t.Fatal(drift, err)
	}
	reader.observation.HeadOID = oid
	reader.observation.BaseRef = "main"
	reader.observation.State = domain.PRMerged
	reader.observation.TestMergeOID = ""
	reader.observation.ResultingOID = strings.Repeat("e", 40)
	reader.observation.MergedAt = time.Now().UnixMilli()
	command.CommandID = "read-merged"
	merged, err := svc.ObservePR(ctx, run.ID, "owner", command)
	if err != nil || merged.Observation.ResultingOID == oid || merged.Observation.State != domain.PRMerged {
		t.Fatal(merged, err)
	}
	history, err := testService(state).PRHistory(ctx, run.ID, "owner", 0)
	if err != nil || len(history.Observations) != 3 || history.Link.Candidate.Target.Commit.OID != oid || history.Link.PRNumber != 7 || history.Link.PRID != "91" || history.Link.ContractHash == "" || history.Observations[0].Observation.State != domain.PROpen || history.Observations[2].Observation.State != domain.PRMerged {
		t.Fatal(history, err)
	}
	response, err = client.Control(ctx, "pr_history", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, PRHistory: &domain.PRHistoryQuery{AfterSequence: first.Sequence}})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	var page domain.PRHistory
	raw, err = domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.DecodeStrict(raw, &page); err != nil {
		t.Fatal(err)
	}

	if len(page.Observations) != 2 || page.NextSequence != merged.Sequence {
		t.Fatal(page, err)
	}
	if _, err := svc.PRHistory(ctx, run.ID, "other", 0); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(current, run) {
		t.Fatal("read changed completed goal", current, err)
	}
	events, err := state.Events(ctx, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, event := range events {
		if event.Kind == "pr.observed" {
			count++
		}
	}
	if count != 3 {
		t.Fatal("observation receipts/events disagree", count)
	}
	effectsAfter, err := state.RunEffects(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(effectsBefore, effectsAfter) {
		t.Fatal("observation created execution/cleanup authority", effectsAfter, err)
	}
	reader.observation.ID = "92"
	command.CommandID = "changed-pr-identity"
	if _, err := svc.ObservePR(ctx, run.ID, "owner", command); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("known PR identity changed", err)
	}
	reader.observation.ID = "91"
	// Read failures do not replace a known merge with absent/closed or enqueue work.
	reader.err = domain.ErrEvidenceUnavailable
	command.CommandID = "unavailable"
	if _, err := svc.ObservePR(ctx, run.ID, "owner", command); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	after, err := svc.PRHistory(ctx, run.ID, "owner", 0)
	if err != nil || !reflect.DeepEqual(history, after) {
		t.Fatal("failed read overwrote history", after, err)
	}
}

type rejectPRObservation struct{ ports.StateStore }
type rejectPRObservationTx struct{ ports.StateTx }

func (s rejectPRObservation) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectPRObservationTx{tx}) })
}
func (t rejectPRObservationTx) AppendEvent(ctx context.Context, e domain.Event) error {
	if e.Kind == "pr.observed" {
		return errors.New("observation receipt unavailable")
	}
	return t.StateTx.AppendEvent(ctx, e)
}
