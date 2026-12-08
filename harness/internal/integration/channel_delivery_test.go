package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func channelDeliveryRun(t *testing.T, state *sqlite.Store) (*kernel.Service, domain.Run, int64) {
	t.Helper()
	registerProject(t, state, "owner", "project", "repo")
	svc := testService(state, kernel.WithOperators([]string{"owner", "other"}))
	bindChannel(t, svc, channelScope())
	receipt, err := svc.SubmitChannelGoal(t.Context(), "owner", channelRequest())
	if err != nil {
		t.Fatal(err)
	}
	run, err := state.ReadRun(t.Context(), receipt.RunID)
	if err != nil {
		t.Fatal(err)
	}
	events, err := state.Events(t.Context(), run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return svc, run, events[0].Sequence
}

func TestChannelDeliverySingleDispatchSurvivesRestartAndDoesNotRepeatUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	svc, run, sequence := channelDeliveryRun(t, state)
	const callers = 6
	prepared := make(chan domain.ChannelDelivery, callers)
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Go(func() {
			r, e := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, sequence)
			prepared <- r
			errs <- e
		})
	}
	wg.Wait()
	close(prepared)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var delivery domain.ChannelDelivery
	for r := range prepared {
		if delivery.ID != "" && !reflect.DeepEqual(delivery, r) {
			t.Fatal("duplicate delivery", delivery, r)
		}
		delivery = r
	}
	if delivery.Status != "pending" || delivery.Notice.Event.RunID != run.ID || delivery.Binding.Command.Identity != channelScope() {
		t.Fatal(delivery)
	}
	claims := make(chan domain.ChannelDelivery, callers)
	errs = make(chan error, callers)
	for range callers {
		wg.Go(func() {
			r, e := svc.BeginChannelDelivery(t.Context(), "owner", delivery.ID, delivery.Version)
			claims <- r
			errs <- e
		})
	}
	wg.Wait()
	close(claims)
	close(errs)
	success := 0
	for err := range errs {
		if err == nil {
			success++
		} else if !errors.Is(err, domain.ErrConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("multiple send rights", success)
	}
	for r := range claims {
		if r.ID != "" {
			delivery = r
		}
	}
	if delivery.Status != "sending" || delivery.ClaimID == "" {
		t.Fatal(delivery)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithOperators([]string{"owner"}))
	current, err := svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
	if err != nil || !reflect.DeepEqual(current, delivery) {
		t.Fatal(current, err)
	}
	unknown, err := svc.RecoverChannelDelivery(t.Context(), "owner", delivery.ID, delivery.Version)
	if err != nil || unknown.Status != "unknown" || unknown.ClaimID != delivery.ClaimID {
		t.Fatal(unknown, err)
	}
	if _, err := svc.BeginChannelDelivery(t.Context(), "owner", delivery.ID, unknown.Version); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unknown reissued a send right", err)
	}
	observed := domain.ChannelDeliveryObservation{ClaimID: delivery.ClaimID, Outcome: "sent", ExternalMessageID: "provider-message-7"}
	sent, err := svc.RecordChannelDelivery(t.Context(), "owner", delivery.ID, observed)
	if err != nil || sent.Status != "sent" || sent.Version != unknown.Version+1 {
		t.Fatal(sent, err)
	}
	again, err := svc.RecordChannelDelivery(t.Context(), "owner", delivery.ID, observed)
	if err != nil || !reflect.DeepEqual(again, sent) {
		t.Fatal(again, err)
	}
	observed.ExternalMessageID = "another-message"
	if _, err := svc.RecordChannelDelivery(t.Context(), "owner", delivery.ID, observed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		history, err := tx.ChannelDeliveryHistory(t.Context(), delivery.ID, 0)
		if err != nil {
			return err
		}
		if len(history) != 4 || history[0].Status != "pending" || history[1].Status != "sending" || history[2].Status != "unknown" || history[3].Status != "sent" {
			t.Fatal("history overwritten", history)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	after, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(after, run) {
		t.Fatal("notification changed Run", after, err)
	}
	attempts, err := state.Attempts(t.Context(), run.ID)
	if err != nil || len(attempts) != 0 {
		t.Fatal(attempts, err)
	}
}

func TestChannelDeliveryUsesOriginBindingAndDoesNotClaimSuccessWhenJournalFails(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, sequence := channelDeliveryRun(t, state)
	if _, err := svc.PrepareChannelDelivery(t.Context(), "other", run.ID, sequence); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, sequence+100); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	delivery, err := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, sequence)
	if err != nil {
		t.Fatal(err)
	}
	blocked := testService(rejectDeliveryStore{state}, kernel.WithOperators([]string{"owner"}))
	if _, err := blocked.BeginChannelDelivery(t.Context(), "owner", delivery.ID, delivery.Version); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	still, err := svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
	if err != nil || !reflect.DeepEqual(still, delivery) {
		t.Fatal("unrecorded send right escaped", still, err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "disable", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 1, Reason: "stop sending"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginChannelDelivery(t.Context(), "owner", delivery.ID, delivery.Version); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	registerProject(t, state, "owner", "other-project", "other-repo")
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "rebind", Identity: channelScope(), ProjectID: "other-project", ExpectedRevision: 2, Enabled: true, Reason: "new project"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginChannelDelivery(t.Context(), "owner", delivery.ID, delivery.Version); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("redirected an old Run notification", err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "restore", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 3, Enabled: true, Reason: "restore original owner/project"}); err != nil {
		t.Fatal(err)
	}
	claim, err := svc.BeginChannelDelivery(t.Context(), "owner", delivery.ID, delivery.Version)
	if err != nil || claim.DispatchBindingRevision != 4 {
		t.Fatal(claim, err)
	}
	observation := domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "sent", ExternalMessageID: "sent-before-local-write-failed"}
	if _, err := blocked.RecordChannelDelivery(t.Context(), "owner", delivery.ID, observation); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	still, err = svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
	if err != nil || still.Status != "sending" {
		t.Fatal("unrecorded success acknowledged", still, err)
	}
	if _, err := svc.BeginChannelDelivery(t.Context(), "owner", delivery.ID, still.Version); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("receipt failure retried external send", err)
	}
	observation.ClaimID = "foreign-send"
	if _, err := svc.RecordChannelDelivery(t.Context(), "owner", delivery.ID, observation); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
}

type rejectDeliveryStore struct{ ports.StateStore }
type rejectDeliveryTx struct{ ports.StateTx }

func (s rejectDeliveryStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectDeliveryTx{tx}) })
}
func (rejectDeliveryTx) CASChannelDelivery(context.Context, domain.ChannelDelivery, int64) error {
	return domain.ErrEvidenceUnavailable
}

func TestChannelDeliveryCannotRouteUnboundRunsOrTurnNotificationCancellationIntoRunCancellation(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, sequence := channelDeliveryRun(t, state)
	other, err := svc.Submit(t.Context(), domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "not-a-channel", ProjectID: "project", RepoID: "repo", Text: "separate goal", Goal: domain.GoalAnswer})
	if err != nil {
		t.Fatal(err)
	}
	otherEvents, err := state.Events(t.Context(), other.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PrepareChannelDelivery(t.Context(), "owner", other.ID, otherEvents[0].Sequence); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("invented a destination for an unbound Run", err)
	}
	if _, err := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, otherEvents[0].Sequence); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("used another Run's event", err)
	}
	if _, err := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, sequence+1); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("low-level channel receipt became an unsolicited notice", err)
	}
	pending, err := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, sequence)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := svc.CancelChannelDelivery(t.Context(), "owner", pending.ID, pending.Version)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatal(cancelled, err)
	}
	if _, err := svc.BeginChannelDelivery(t.Context(), "owner", cancelled.ID, cancelled.Version); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled notification sent", err)
	}
	current, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(current, run) {
		t.Fatal("notification cancellation changed Run", current, err)
	}
}
