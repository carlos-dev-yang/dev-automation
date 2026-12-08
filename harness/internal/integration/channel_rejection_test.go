package integration_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestUnadmittedChannelRejectionPersistsReasonWithoutInventingRun(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner"}))
	u := receptionUpdate()
	u.Envelope.Text = "/ask 코드 설명"
	rejected, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u)
	if err != nil || rejected.Disposition != "rejected" || rejected.Reason != "binding_unavailable" || rejected.RunID != "" || !rejected.Valid() {
		t.Fatal(rejected, err)
	}
	bindChannel(t, svc, channelScope())
	request := channelRequest()
	request.Envelope = *u.Envelope
	if _, err := svc.SubmitChannelGoal(t.Context(), "owner", request); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("common admission bypassed prior rejection", err)
	}
	again, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u)
	if err != nil || !reflect.DeepEqual(again, rejected) {
		t.Fatal("registration retroactively changed rejection", again, err)
	}
	// A new recognized request must go through common admission, never rejection.
	u.Sequence++
	e := *u.Envelope
	e.MessageID = "new-command"
	u.Envelope = &e
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("known authorized command silently dropped", err)
	}
	for _, tc := range []struct{ text, reason string }{{"/cancel missing", "invalid_command"}, {"아직 분류되지 않은 자연어", "command_unavailable"}} {
		u.Sequence++
		e := *u.Envelope
		e.MessageID += "-next"
		e.Text = tc.text
		u.Envelope = &e
		r, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u)
		if err != nil || r.Reason != tc.reason || r.RunID != "" || r.Update.Envelope.Text != tc.text {
			t.Fatal(r, err)
		}
		cursor, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.AdvanceChannelCursor(t.Context(), "owner", cursor, cursor.NextOffset, []domain.ChannelUpdate{u}); err != nil {
			t.Fatal("explicit rejection blocked cursor", err)
		}
	}
	ids, err := state.DispatchRuns(t.Context(), "", 100)
	if err != nil || len(ids) != 0 {
		t.Fatal("rejected update created work", ids, err)
	}
}

func TestRejectionCannotHideAlreadyAdmittedFactsOrStorageFailures(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	u := receptionUpdate()
	r, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u)
	if err != nil || r.Disposition != "accepted" || r.RunID != run.ID || r.Reason != "" {
		t.Fatal("existing admission was classified away", r, err)
	}
	u.Sequence++
	e := *u.Envelope
	e.MessageID = "unavailable"
	e.Text = "unsupported command"
	u.Envelope = &e
	bad := testService(rejectReceptionStore{StateStore: state}, kernel.WithOperators([]string{"owner"}))
	if _, err := bad.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("storage failure reported as rejection success", err)
	}
	c, err := svc.ReadChannelCursor(t.Context(), "owner", u.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdvanceChannelCursor(t.Context(), "owner", c, 0, []domain.ChannelUpdate{u}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unrecorded rejection acknowledged", err)
	}
	if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyChannelControl(t.Context(), "owner", domain.ChannelControlRequest{Envelope: *u.Envelope, ExpectedBindingRevision: 1, Action: "cancel", RunID: run.ID, ExpectedRunVersion: run.Version}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("common control bypassed prior rejection", err)
	}
}
