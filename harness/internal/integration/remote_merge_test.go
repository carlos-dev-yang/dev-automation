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

type mergeCommitReader struct {
	observation  domain.RemoteCommitObservation
	calls        int
	beforeReturn func()
}

func (r *mergeCommitReader) ReadCommit(context.Context, domain.RemoteCommitRequest) (domain.RemoteCommitObservation, error) {
	r.calls++
	if r.beforeReturn != nil {
		r.beforeReturn()
	}
	return r.observation, nil
}
func TestObservedRemoteMergeConfirmsExactResultWithoutRewritingGoal(t *testing.T) {
	for _, name := range []string{"merge_parents", "single_parent_tree", "first_merged_observation"} {
		single := name == "single_parent_tree"
		t.Run(name, func(t *testing.T) {
			state, fs, _, provider, inspector, run, publish := acceptanceFixtureWithLink(t, name != "first_merged_observation")
			provider.observation.State = domain.PRMerged
			provider.observation.Draft = false
			provider.observation.MergedAt = time.Now().UnixMilli()
			provider.observation.TestMergeOID = ""
			provider.observation.ResultingOID = strings.Repeat("e", 40)
			commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: provider.observation.ResultingOID, TreeOID: strings.Repeat("d", 40), Parents: []string{publish.BaseOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
			if !single {
				commit.observation.Parents = append(commit.observation.Parents, publish.CandidateOID)
			}
			// GitHub's PR base may already show the result. The actual first parent is
			// the integration base; do not confuse a moving base field with that parent.
			provider.observation.BaseOID = provider.observation.ResultingOID
			svc := testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithRemoteMergeConfirmation(commit, inspector))
			holdFinalizationForMerge(t, state, run.ID)
			command := domain.PRObserveCommand{CommandID: "merged", ExpectedRunVersion: run.Version, RemoteID: "origin", Number: 7, Reason: "confirm actual merged candidate"}
			r := observeMergeOverHTTP(t, svc, run.ID, command)
			if r.Merge == nil || !r.Merge.Confirmed() || r.Merge.Commit.OID == publish.CandidateOID || r.Merge.Integration.BaseOID != publish.BaseOID {
				t.Fatal(r)
			}
			var effect domain.Effect
			if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
				var err error
				effect, err = tx.ReadEffectByKey(t.Context(), "remote_merge_confirmed:"+string(run.ID))
				return err
			}); err != nil || effect.State != "succeeded" {
				t.Fatal(effect, err)
			}

			f, err := state.ReadFinalization(t.Context(), run.ID)
			if err != nil || f.Status != "running" || f.Blocker != "" || f.NextEligibleAt != 0 {
				t.Fatal("merge did not release cleanup wait", f, err)
			}
			reads := commit.calls + provider.calls
			replay, err := svc.ObservePR(t.Context(), run.ID, "owner", command)
			if err != nil || !reflect.DeepEqual(replay, r) || commit.calls+provider.calls != reads || provider.writes != 0 {
				t.Fatal(replay, err)
			}
			actual, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(actual, run) {
				t.Fatal("historical merge changed Run outcome", actual, err)
			}
		})
	}
}
func TestObservedRemoteMergeRetainsFactsWithoutCleanupAuthorityOnMismatch(t *testing.T) {
	for _, mode := range []string{"tree_changed", "wrong_parent", "base_not_in_candidate", "pr_changed", "missing_evidence"} {
		t.Run(mode, func(t *testing.T) {
			state, fs, _, provider, inspector, run, publish := acceptanceFixture(t)
			provider.observation.State, provider.observation.Draft = domain.PRMerged, false
			provider.observation.MergedAt = time.Now().UnixMilli()
			provider.observation.TestMergeOID = ""
			provider.observation.ResultingOID = strings.Repeat("e", 40)
			commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: provider.observation.ResultingOID, TreeOID: strings.Repeat("d", 40), Parents: []string{publish.BaseOID, publish.CandidateOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
			switch mode {
			case "tree_changed":
				commit.observation.TreeOID = strings.Repeat("f", 40)
			case "wrong_parent":
				commit.observation.Parents[1] = strings.Repeat("f", 40)
			case "base_not_in_candidate":
				inspector.reject = true
			case "pr_changed":
				commit.beforeReturn = func() { provider.observation.ResultingOID = strings.Repeat("f", 40) }
			case "missing_evidence":
				if err := fs.Close(); err != nil {
					t.Fatal(err)
				}
			}
			svc := testService(state, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithRemoteMergeConfirmation(commit, inspector))
			r, err := svc.ObservePR(t.Context(), run.ID, "owner", domain.PRObserveCommand{CommandID: mode, ExpectedRunVersion: run.Version, RemoteID: "origin", Number: 7, Reason: "retain actual merge without inventing proof"})
			if err != nil || r.Observation.State != domain.PRMerged || r.Merge == nil || r.Merge.Confirmed() || r.Merge.FailureCode == "" {
				t.Fatal(r, err)
			}
			if mode == "pr_changed" && (r.Merge.After == nil || r.Merge.After.ResultingOID == r.Observation.ResultingOID) {
				t.Fatal("changed PR fact discarded", r.Merge)
			}
			err = state.Transact(t.Context(), func(tx ports.StateTx) error {
				_, err := tx.ReadEffectByKey(t.Context(), "remote_merge_confirmed:"+string(run.ID))
				return err
			})
			if !errors.Is(err, domain.ErrNotFound) {
				t.Fatal("unproven merge authorized cleanup", err)
			}
		})
	}
}

func holdFinalizationForMerge(t *testing.T, state ports.StateStore, id domain.RunID) {
	t.Helper()
	err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		f, err := tx.ReadFinalization(t.Context(), id)
		if err != nil {
			return err
		}
		e, err := tx.ReadEffect(t.Context(), f.EffectID)
		if err != nil {
			return err
		}
		previous := e.State
		e.State = "executing"
		e.ManagementDeadline = time.Now().Add(-time.Minute).UnixMilli()
		if err := tx.WriteManagedEffect(t.Context(), e, previous); err != nil {
			return err
		}
		f.Status = "blocked"
		f.Blocker = "awaiting_integration"
		return tx.CASFinalization(t.Context(), f, f.Version)
	})
	if err != nil {
		t.Fatal(err)
	}
}

type rejectMergedPRStore struct{ ports.StateStore }
type rejectMergedPRTx struct{ ports.StateTx }

func (s rejectMergedPRStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectMergedPRTx{tx}) })
}
func (tx rejectMergedPRTx) AppendEvent(ctx context.Context, e domain.Event) error {
	if e.Kind == "pr.observed" && e.EntityID == "merge-save" {
		return errors.New("merge observation event storage unavailable")
	}
	return tx.StateTx.AppendEvent(ctx, e)
}
func TestObservedRemoteMergeAndCleanupTriggerRollbackTogether(t *testing.T) {
	state, fs, _, provider, inspector, run, publish := acceptanceFixture(t)
	holdFinalizationForMerge(t, state, run.ID)
	prior, err := state.ReadFinalization(t.Context(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	provider.observation.State, provider.observation.Draft = domain.PRMerged, false
	provider.observation.MergedAt = time.Now().UnixMilli()
	provider.observation.TestMergeOID = ""
	provider.observation.ResultingOID = strings.Repeat("e", 40)
	commit := &mergeCommitReader{observation: domain.RemoteCommitObservation{Repository: provider.observation.Repository, OID: provider.observation.ResultingOID, TreeOID: strings.Repeat("d", 40), Parents: []string{publish.BaseOID, publish.CandidateOID}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: "fixture"}}
	svc := testService(rejectMergedPRStore{state}, kernel.WithEvidence(fs), kernel.WithPRReader(provider), kernel.WithRemoteMergeConfirmation(commit, inspector))
	command := domain.PRObserveCommand{CommandID: "merge-save", ExpectedRunVersion: run.Version, RemoteID: "origin", Number: 7, Reason: "store proof and trigger atomically"}
	if r, err := svc.ObservePR(t.Context(), run.ID, "owner", command); err == nil || r.Sequence != 0 {
		t.Fatal(r, err)
	}
	actual, err := state.ReadFinalization(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(actual, prior) {
		t.Fatal("cleanup released without stored observation", actual, err)
	}
	err = state.Transact(t.Context(), func(tx ports.StateTx) error {
		_, err := tx.ReadEffectByKey(t.Context(), "remote_merge_confirmed:"+string(run.ID))
		return err
	})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("confirmation survived failed event transaction", err)
	}
}

// Exercise the existing authenticated control route and strict receipt decoding;
// merge confirmation must not need a second public endpoint or worker authority.
func observeMergeOverHTTP(t *testing.T, svc *kernel.Service, id domain.RunID, command domain.PRObserveCommand) domain.PRObservationReceipt {
	t.Helper()
	common := api.NewManaged(svc, nil)
	auth, err := protocol.OperatorAuth("owner", strings.Repeat("m", 32))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, strings.Repeat("m", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	request := api.ControlRequest{SchemaVersion: "v2", RunID: id, PRObserve: &command}
	if _, err := common.Control(t.Context(), "observe_pr", request, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("worker authorized merge cleanup", err)
	}
	response, err := client.Control(t.Context(), "observe_pr", request)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var receipt domain.PRObservationReceipt
	if err := domain.DecodeStrict(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}
