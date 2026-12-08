package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type fixtureChannelSender struct {
	checkErr error
	sends    atomic.Int32
	send     func(context.Context, domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error)
}

func (s *fixtureChannelSender) CheckDelivery(domain.ChannelDelivery) error { return s.checkErr }
func (s *fixtureChannelSender) Send(ctx context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
	s.sends.Add(1)
	return s.send(ctx, d)
}

func preparedChannelDelivery(t *testing.T) (*sqlite.Store, *kernel.Service, domain.ChannelDelivery) {
	t.Helper()
	state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	svc, run, sequence := channelDeliveryRun(t, state)
	d, err := svc.PrepareChannelDelivery(t.Context(), "owner", run.ID, sequence)
	if err != nil {
		t.Fatal(err)
	}
	return state, svc, d
}

func TestChannelDispatchConsumesOneDurableRightBeforeCallingSender(t *testing.T) {
	_, svc, delivery := preparedChannelDelivery(t)
	sender := &fixtureChannelSender{send: func(ctx context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
		stored, err := svc.ReadChannelDelivery(ctx, "owner", d.ID)
		if err != nil || stored.Status != "sending" || stored.ClaimID != d.ClaimID {
			t.Error("send preceded durable authority", stored, err)
		}
		return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "sent", ExternalMessageID: "message-1"}, nil
	}}
	driver, err := channels.NewDeliveryDriver(svc, sender)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Go(func() { _, err := driver.Dispatch(t.Context(), "owner", delivery.ID, delivery.Version); errs <- err })
	}
	wg.Wait()
	close(errs)
	succeeded := 0
	for err := range errs {
		if err == nil {
			succeeded++
		} else if !errors.Is(err, domain.ErrConflict) {
			t.Fatal(err)
		}
	}
	if succeeded != 1 || sender.sends.Load() != 1 {
		t.Fatal(succeeded, sender.sends.Load())
	}
	stored, err := svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
	if err != nil || stored.Status != "sent" {
		t.Fatal(stored, err)
	}
	if _, err := driver.Dispatch(t.Context(), "owner", delivery.ID, stored.Version); !errors.Is(err, domain.ErrConflict) || sender.sends.Load() != 1 {
		t.Fatal("repeat dispatch resent", err)
	}
}

type rejectDispatchReceipt struct{ ports.ChannelDeliveryAuthority }

func (rejectDispatchReceipt) RecordChannelDelivery(context.Context, string, string, domain.ChannelDeliveryObservation) (domain.ChannelDelivery, error) {
	return domain.ChannelDelivery{}, domain.ErrEvidenceUnavailable
}

func TestChannelDispatchPreservesUncertaintyAcrossRequestCancelReceiptFailureAndLifetimeEnd(t *testing.T) {
	for _, mode := range []string{"request_cancel", "receipt_failure", "lifetime_end", "malformed_sender"} {
		t.Run(mode, func(t *testing.T) {
			_, svc, delivery := preparedChannelDelivery(t)
			work, cancel := context.WithCancel(t.Context())
			defer cancel()
			lifetime, end := context.WithCancel(t.Context())
			defer end()
			sender := &fixtureChannelSender{send: func(_ context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
				switch mode {
				case "request_cancel":
					cancel()
					return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "unknown", FailureCode: "transport_error"}, nil
				case "lifetime_end":
					end()
				case "malformed_sender":
					return domain.ChannelDeliveryObservation{ClaimID: "another-claim", Outcome: "sent", ExternalMessageID: "untrusted"}, nil
				}
				return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "sent", ExternalMessageID: "sent-before-record"}, nil
			}}
			var authority ports.ChannelDeliveryAuthority = svc
			if mode == "receipt_failure" {
				authority = rejectDispatchReceipt{svc}
			}
			driver, err := channels.NewDeliveryDriver(authority, sender)
			if err != nil {
				t.Fatal(err)
			}
			result, err := driver.Dispatch(lifecycle.Bind(work, lifetime), "owner", delivery.ID, delivery.Version)
			if mode == "receipt_failure" || mode == "lifetime_end" {
				if err == nil || result.ID != "" {
					t.Fatal("unrecorded send acknowledged", result, err)
				}
			} else if err != nil || result.Status != "unknown" {
				t.Fatal(result, err)
			}
			stored, err := svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "receipt_failure" || mode == "lifetime_end" {
				if stored.Status != "sending" {
					t.Fatal(stored)
				}
			} else if stored.Status != "unknown" {
				t.Fatal(stored)
			}
			if _, err := driver.Dispatch(t.Context(), "owner", delivery.ID, stored.Version); !errors.Is(err, domain.ErrConflict) || sender.sends.Load() != 1 {
				t.Fatal("uncertainty retried external send", err, sender.sends.Load())
			}
		})
	}
}

func TestChannelDispatchPreflightCannotConsumeAuthorityOrBypassOwner(t *testing.T) {
	_, svc, delivery := preparedChannelDelivery(t)
	sender := &fixtureChannelSender{checkErr: domain.ErrUnsupported}
	driver, err := channels.NewDeliveryDriver(svc, sender)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Dispatch(t.Context(), "owner", delivery.ID, delivery.Version); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := driver.Dispatch(t.Context(), "other", delivery.ID, delivery.Version); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	still, err := svc.ReadChannelDelivery(t.Context(), "owner", delivery.ID)
	if err != nil || still.Status != "pending" || still.Version != delivery.Version || sender.sends.Load() != 0 {
		t.Fatal(still, err, sender.sends.Load())
	}
}
