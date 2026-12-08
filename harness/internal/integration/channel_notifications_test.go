package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func appendNotificationWait(t *testing.T, state *sqlite.Store, id domain.RunID) {
	t.Helper()
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		run, err := tx.ReadRun(t.Context(), id)
		if err != nil {
			return err
		}
		run.Status, run.WaitReason = domain.RunWaiting, "budget"
		if err := tx.CASRun(t.Context(), run, run.Version); err != nil {
			return err
		}
		for range 3 {
			if err := tx.AppendEvent(t.Context(), domain.Event{RunID: id, Kind: "budget.waiting", EntityID: string(id), Payload: `{"private":"not-a-message"}`, CreatedAt: time.Now().UnixMilli()}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestChannelNotificationsCoalesceStateAndNeverReissueUnknown(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	first, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(first.Prepared) != 1 {
		t.Fatal(first, err)
	}
	appendNotificationWait(t, state, run.ID)
	waiting, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(waiting.Prepared) != 1 {
		t.Fatal("same batch emitted repeated waits", waiting, err)
	}
	prior, err := svc.ReadChannelDelivery(t.Context(), "owner", first.Prepared[0])
	if err != nil || prior.Status != "cancelled" {
		t.Fatal("obsolete pending notice remained sendable", prior, err)
	}
	current, err := svc.ReadChannelDelivery(t.Context(), "owner", waiting.Prepared[0])
	if err != nil || current.Notice.RunStatus != domain.RunWaiting || current.Notice.WaitReason != "budget" {
		t.Fatal(current, err)
	}
	claim, err := svc.BeginChannelDelivery(t.Context(), "owner", current.ID, current.Version)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := svc.RecordChannelDelivery(t.Context(), "owner", claim.ID, domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "unknown", FailureCode: "transport_error"})
	if err != nil {
		t.Fatal(err)
	}
	appendNotificationWait(t, state, run.ID) // new event sequence/Run version, same user-facing state
	same, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(same.Prepared) != 0 {
		t.Fatal("same state reissued unknown delivery", same, err)
	}
	if err := svc.Cancel(t.Context(), run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	changed, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(changed.Prepared) != 1 {
		t.Fatal(changed, err)
	}
	stillUnknown, err := svc.ReadChannelDelivery(t.Context(), "owner", unknown.ID)
	if err != nil || stillUnknown.Status != "unknown" || stillUnknown.ClaimID != unknown.ClaimID {
		t.Fatal("new state rewrote an issued claim", stillUnknown, err)
	}
	if _, err := svc.MaterializeChannelNotifications(t.Context(), "other", "bot-1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign owner consumed cursor", err)
	}
}

type rejectNotificationCursorStore struct{ ports.StateStore }
type rejectNotificationCursorTx struct{ ports.StateTx }

func (s rejectNotificationCursorStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectNotificationCursorTx{tx}) })
}
func (rejectNotificationCursorTx) CASChannelNotificationCursor(context.Context, domain.ChannelNotificationCursor, int64) error {
	return domain.ErrEvidenceUnavailable
}

func TestChannelNotificationCursorFailureRollsBackPreparationAndConcurrentReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	svc, run, sequence := channelDeliveryRun(t, state)
	broken := testService(rejectNotificationCursorStore{StateStore: state}, kernel.WithOperators([]string{"owner"}))
	if _, err := broken.MaterializeChannelNotifications(t.Context(), "owner", "bot-1"); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	if _, err := svc.ReadChannelDelivery(t.Context(), "owner", domain.ChannelDeliveryID(run.ID, sequence)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("failed cursor left untracked delivery", err)
	}
	var prepared atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			r, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
			if err != nil {
				t.Error(err)
			}
			prepared.Add(int32(len(r.Prepared)))
		})
	}
	wg.Wait()
	if prepared.Load() != 1 {
		t.Fatal("concurrent replay produced duplicates", prepared.Load())
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithOperators([]string{"owner"}))
	replayed, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(replayed.Prepared) != 0 || replayed.Scanned != 0 {
		t.Fatal("restart repeated history", replayed, err)
	}
}

func TestChannelNotificationsSkipUnboundOrDisabledOrigins(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, run, _ := channelDeliveryRun(t, state)
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "disabled", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 1, Reason: "stop notifications"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Submit(t.Context(), domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "no-channel", ProjectID: "project", RepoID: "repo", Text: "local query", Goal: domain.GoalAnswer}); err != nil {
		t.Fatal(err)
	}
	r, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(r.Prepared) != 0 || r.Scanned < 3 {
		t.Fatal("invented route or stopped cursor", r, err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "restored", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 2, Enabled: true, Reason: "new notices only"}); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1"); err != nil || len(r.Prepared) != 0 {
		t.Fatal("restoration replayed disabled history", r, err)
	}
	if err := svc.Cancel(t.Context(), run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1"); err != nil || len(r.Prepared) != 1 {
		t.Fatal("new authorized state not notified", r, err)
	}
}
