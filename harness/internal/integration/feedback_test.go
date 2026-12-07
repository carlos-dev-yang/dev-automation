package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestFeedbackRecordsSourceWithoutGrantingExecutionOrChangingAttempt(t *testing.T) {
	ctx := context.Background()
	state, svc, run := plannedRun(t)
	ids, _ := state.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	effects, _ := state.PendingEffects(ctx, 10)
	start, err := svc.BeginStart(ctx, effects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	wakes := 0
	app := api.NewManaged(svc, func() { wakes++ })
	body := domain.FeedbackBody{Category: "skill", Summary: "rule conflicts with approved scope", Details: "Investigate before changing the rule.", ClaimedEvidenceRefs: []string{"unverified:claim"}}
	raw, _ := json.Marshal(body)
	request := api.Request{SchemaVersion: "v2", CommandID: "report-one", ProjectID: "p", Payload: raw}
	principal := api.Principal{AttemptToken: start.Token}
	forged := request
	forged.ProjectID = "foreign-project"
	if _, err := app.Invoke(ctx, "report", forged, principal); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("report borrowed project", err)
	}
	copied := body
	copied.RunID = run.ID
	forged = request
	forged.Payload, _ = json.Marshal(copied)
	if _, err := app.Invoke(ctx, "report", forged, principal); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("worker selected Run identity", err)
	}
	result, err := app.Invoke(ctx, "report", request, principal)
	if err != nil {
		t.Fatal(err)
	}
	record, ok := result.(domain.FeedbackRecord)
	if !ok || record.ID == "" || record.Status != "untriaged" || record.RunID != run.ID || record.AttemptID != start.Attempt.ID || record.InputRef != start.Attempt.InputRef || record.PlanRevision != run.PlanRevision || record.Body.Summary != body.Summary {
		t.Fatal("lost source or claimed improvement", result)
	}
	replay, err := app.Invoke(ctx, "report", request, principal)
	if err != nil || replay.(domain.FeedbackRecord).ID != record.ID {
		t.Fatal(replay, err)
	}
	observed, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	pending, _ := state.PendingEffects(ctx, 10)
	if observed.Version != run.Version || len(attempts) != 1 || attempts[0].TokenRevoked || attempts[0].Status != domain.AttemptStarting || len(pending) != 0 || wakes != 0 {
		t.Fatal("report executed, revoked, or approved work", observed, attempts, pending, wakes)
	}
	read := api.Request{SchemaVersion: "v2", ProjectID: "p", Read: &api.ReadRequest{ResourceType: "feedback", FeedbackID: record.ID}}
	if _, err := app.Invoke(ctx, "read", read, api.Principal{Actor: "foreign"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	ownerView, err := app.Invoke(ctx, "read", read, api.Principal{Actor: "owner"})
	if err != nil || ownerView.(domain.FeedbackRecord).ID != record.ID {
		t.Fatal(ownerView, err)
	}
	if _, err := app.Invoke(ctx, "read", read, principal); err == nil {
		t.Fatal("worker used owner feedback read")
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Invoke(ctx, "report", request, principal); err != nil {
		t.Fatal("revoked identical receipt unavailable", err)
	}
	changed := request
	changed.CommandID = "after-revoke"
	if _, err := app.Invoke(ctx, "report", changed, principal); err == nil {
		t.Fatal("revoked reporter accepted new content")
	}
	changed = request
	body.Summary = "different"
	changed.Payload, _ = json.Marshal(body)
	if _, err := app.Invoke(ctx, "report", changed, principal); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("reused command overwrote observation", err)
	}
	// An owner can report after cancellation, with the original Run association.
	body.RunID = run.ID
	raw, _ = json.Marshal(body)
	request.Payload = raw
	request.CommandID = "after-cancel-owner"
	result, err = app.Invoke(ctx, "report", request, api.Principal{Actor: "owner"})
	if err != nil || result.(domain.FeedbackRecord).AttemptID != "" {
		t.Fatal(result, err)
	}
}

type failFeedbackCommit struct {
	ports.StateStore
	fail bool
}

func (s *failFeedbackCommit) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error {
		if err := fn(tx); err != nil {
			return err
		}
		if s.fail {
			return errors.New("injected transaction failure")
		}
		return nil
	})
}
func TestFeedbackCommitFailureCannotAcknowledgeOrCreateRun(t *testing.T) {
	ctx := context.Background()
	state, _, run := plannedRun(t)
	failing := &failFeedbackCommit{StateStore: state, fail: true}
	svc := testService(failing)
	app := api.NewManaged(svc, nil)
	req := api.Request{SchemaVersion: "v2", CommandID: "inbox-one", ProjectID: "p", Payload: []byte(`{"category":"harness","summary":"observed problem","details":"cause not known","claimed_evidence_refs":[]}`)}
	if _, err := app.Invoke(ctx, "report", req, api.Principal{Actor: "owner"}); err == nil {
		t.Fatal("failed commit acknowledged")
	}
	failing.fail = false
	stored, err := app.Invoke(ctx, "report", req, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	record := stored.(domain.FeedbackRecord)
	if record.RunID != "" || record.Status != "untriaged" {
		t.Fatal(record)
	}
	if _, err := app.Invoke(ctx, "report", req, api.Principal{Actor: "foreign"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	replay, err := testService(state).ReportFeedback(ctx, "owner", "p", "inbox-one", record.Body)
	if err != nil || replay.ID != record.ID {
		t.Fatal("receipt did not survive reconstruction", replay, err)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	if current.Version != run.Version || len(attempts) != 0 {
		t.Fatal("inbox triggered existing work", current, attempts)
	}
}
