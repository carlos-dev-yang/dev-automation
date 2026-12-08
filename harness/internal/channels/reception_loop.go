package channels

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"time"
)

var ErrReceptionSuspended = errors.New("channel_reception_suspended")

// Run polls until cancellation or a bounded failure limit. Suspension affects
// only this receiver; it does not cancel Runs or retry any delivery writes.
func (d *ReceptionDriver) Run(ctx context.Context) error {
	return runReceptionLoop(ctx, d.Poll, waitReception)
}

func runReceptionLoop(ctx context.Context, poll func(context.Context) (ReceptionResult, error), wait func(context.Context, time.Duration) error) error {
	failures := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := poll(ctx)
		if cancelled := ctx.Err(); cancelled != nil {
			return cancelled
		}
		delay := 250 * time.Millisecond
		if err == nil {
			failures = 0
		} else {
			failures++
			var suspend bool
			delay, suspend = receptionBackoff(err, failures)
			if suspend {
				return errors.Join(ErrReceptionSuspended, err)
			}
		}
		if err := wait(ctx, delay); err != nil {
			return err
		}
	}
}

func receptionBackoff(err error, failures int) (time.Duration, bool) {
	if failures >= 3 || errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrInvalidRequest) {
		return 0, true
	}
	delay := time.Duration(failures) * time.Second
	var failure *domain.ChannelPollFailure
	if !errors.As(err, &failure) {
		return delay, false
	}
	if failure.Code == "authentication_failed" || failure.Code == "poll_conflict" || failure.Code == "invalid_request" || failure.RetryAfterSeconds < 0 || failure.RetryAfterSeconds > 30 {
		return 0, true
	}
	if retry := time.Duration(failure.RetryAfterSeconds) * time.Second; retry > delay {
		delay = retry
	}
	return delay, false
}

func waitReception(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
