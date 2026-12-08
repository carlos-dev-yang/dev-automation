package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestNotificationDispatchFindsPersistedPendingAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	svc, _, _ := channelDeliveryRun(t, state)
	materialized, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(materialized.Prepared) != 1 {
		t.Fatal(materialized, err)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithOperators([]string{"owner"}))
	sender := &fixtureChannelSender{send: func(ctx context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
		stored, err := svc.ReadChannelDelivery(ctx, "owner", d.ID)
		if err != nil || stored.Status != "sending" || stored.ClaimID != d.ClaimID {
			t.Error(stored, err)
		}
		return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "sent", ExternalMessageID: "result-1"}, nil
	}}
	delivery, err := channels.NewDeliveryDriver(svc, sender)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := channels.NewNotificationDriver(svc, delivery, "owner", "bot-1")
	if err != nil {
		t.Fatal(err)
	}
	result, err := driver.Tick(t.Context())
	if err != nil || result.DeliveryID != materialized.Prepared[0] || result.Outcome != "sent" || sender.sends.Load() != 1 {
		t.Fatal(result, err)
	}
	result, err = driver.Tick(t.Context())
	if err != nil || result.DeliveryID != "" || sender.sends.Load() != 1 {
		t.Fatal("replayed sent notification", result, err)
	}
}

func TestNotificationDispatchRetiresDisabledPendingWithoutCallingProvider(t *testing.T) {
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	svc, _, _ := channelDeliveryRun(t, state)
	materialized, err := svc.MaterializeChannelNotifications(t.Context(), "owner", "bot-1")
	if err != nil || len(materialized.Prepared) != 1 {
		t.Fatal(materialized, err)
	}
	if _, err := svc.SetChannelBinding(t.Context(), "owner", domain.ChannelBindingCommand{CommandID: "disable-before-send", Identity: channelScope(), ProjectID: "project", ExpectedRevision: 1, Reason: "do not send"}); err != nil {
		t.Fatal(err)
	}
	sender := &fixtureChannelSender{send: func(context.Context, domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
		t.Error("disabled delivery was sent")
		return domain.ChannelDeliveryObservation{}, domain.ErrUnsupported
	}}
	delivery, err := channels.NewDeliveryDriver(svc, sender)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := channels.NewNotificationDriver(svc, delivery, "owner", "bot-1")
	if err != nil {
		t.Fatal(err)
	}
	result, err := driver.Tick(t.Context())
	if err != nil || result.DeliveryID != "" || sender.sends.Load() != 0 {
		t.Fatal(result, err)
	}
	prior, err := svc.ReadChannelDelivery(t.Context(), "owner", materialized.Prepared[0])
	if err != nil || prior.Status != "cancelled" {
		t.Fatal("disabled pending stayed live", prior, err)
	}
}

func TestNotificationDispatchSuspendsOnUnknownOrUnrecordedWrite(t *testing.T) {
	for _, mode := range []string{"unknown", "receipt_failure", "rate_limit"} {
		t.Run(mode, func(t *testing.T) {
			state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer state.Close()
			svc, _, _ := channelDeliveryRun(t, state)
			sender := &fixtureChannelSender{send: func(_ context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
				if mode == "rate_limit" {
					return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "not_sent", FailureCode: "rate_limited", RetryAfterSeconds: 120}, nil
				}
				return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "unknown", FailureCode: "transport_error"}, nil
			}}
			var delivery *channels.DeliveryDriver
			if mode == "receipt_failure" {
				delivery, err = channels.NewDeliveryDriver(rejectDispatchReceipt{svc}, sender)
			} else {
				delivery, err = channels.NewDeliveryDriver(svc, sender)
			}
			if err != nil {
				t.Fatal(err)
			}
			driver, err := channels.NewNotificationDriver(svc, delivery, "owner", "bot-1")
			if err != nil {
				t.Fatal(err)
			}
			loopErr := driver.Run(t.Context())
			var failure *channels.NotificationFailure
			if !errors.As(loopErr, &failure) || failure.DeliveryID == "" {
				t.Fatal("lost dispatch identity", loopErr)
			}
			if mode == "rate_limit" && (failure.Code != "rate_limited" || failure.RetryAfterSeconds != 120) {
				t.Fatal("lost backoff evidence", failure)
			}
			if err := loopErr; !errors.Is(err, channels.ErrNotificationSuspended) {
				t.Fatal("uncertain write did not stop loop", err)
			}
			if sender.sends.Load() != 1 {
				t.Fatal("write retried", sender.sends.Load())
			}
			result, err := driver.Tick(t.Context())
			if err != nil || result.DeliveryID != "" || sender.sends.Load() != 1 {
				t.Fatal("explicit restart reissued claim", result, err)
			}
		})
	}
}
