package channels

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestReceptionLoopBoundsFailuresAndResetsOnlyAfterWholeBatchSuccess(t *testing.T) {
	failure := errors.New("storage unavailable")
	calls := 0
	var waits []time.Duration
	err := runReceptionLoop(t.Context(), func(context.Context) (ReceptionResult, error) {
		calls++
		if calls == 3 {
			return ReceptionResult{}, nil
		}
		return ReceptionResult{}, failure
	}, func(_ context.Context, delay time.Duration) error { waits = append(waits, delay); return nil })
	if !errors.Is(err, ErrReceptionSuspended) || !errors.Is(err, failure) || calls != 6 || !reflect.DeepEqual(waits, []time.Duration{time.Second, 2 * time.Second, 250 * time.Millisecond, time.Second, 2 * time.Second}) {
		t.Fatal(calls, waits, err)
	}
}

func TestReceptionLoopHonorsRateLimitAndDoesNotKeepRetryingPermanentFailures(t *testing.T) {
	for _, tc := range []struct {
		code    string
		seconds int64
		calls   int
		waits   []time.Duration
	}{
		{"rate_limited", 7, 3, []time.Duration{7 * time.Second, 7 * time.Second}},
		{"rate_limited", 120, 1, nil},
		{"poll_conflict", 0, 1, nil},
		{"authentication_failed", 0, 1, nil},
		{"invalid_request", 0, 1, nil},
	} {
		calls := 0
		var waits []time.Duration
		err := runReceptionLoop(t.Context(), func(context.Context) (ReceptionResult, error) {
			calls++
			return ReceptionResult{}, &domain.ChannelPollFailure{Code: tc.code, RetryAfterSeconds: tc.seconds}
		}, func(_ context.Context, delay time.Duration) error { waits = append(waits, delay); return nil })
		if !errors.Is(err, ErrReceptionSuspended) || calls != tc.calls || !reflect.DeepEqual(waits, tc.waits) {
			t.Fatal(tc, calls, waits, err)
		}
	}
}

func TestReceptionLoopCancellationDuringBackoffStopsBeforeNextPoll(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan struct{})
	done := make(chan error, 1)
	calls := 0
	go func() {
		done <- runReceptionLoop(ctx, func(context.Context) (ReceptionResult, error) {
			calls++
			return ReceptionResult{}, errors.New("temporary outage")
		}, func(ctx context.Context, delay time.Duration) error { close(entered); return waitReception(ctx, delay) })
	}()
	<-entered
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatal(err, calls)
		}
	case <-time.After(time.Second):
		t.Fatal("backoff ignored cancellation")
	}
}
