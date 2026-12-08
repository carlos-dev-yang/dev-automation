package app

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
)

func (r *daemonRuntime) startNotifications(ctx context.Context) {
	if r.notifications == nil {
		return
	}
	joined := make(chan struct{})
	r.notificationsJoined = joined
	go func() {
		defer close(joined)
		if err := r.notifications.Run(ctx); err != nil && ctx.Err() == nil {
			r.reportNotifications(err)
		}
	}()
}

func (r *daemonRuntime) joinNotifications(ctx context.Context) error {
	if r.notificationsJoined == nil {
		return nil
	}
	select {
	case <-r.notificationsJoined:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *daemonRuntime) reportNotifications(err error) {
	code := api.ErrorResponse("", err).Error.Code
	var id, outcome string
	var retry int64
	var failure *channels.NotificationFailure
	if errors.As(err, &failure) {
		id, outcome, code, retry = failure.DeliveryID, failure.Outcome, failure.Code, failure.RetryAfterSeconds
	}
	r.log.Warn("channel notifications suspended", "account_id", r.config.ChannelProvider.AccountID, "delivery_id", id, "outcome", outcome, "code", code, "retry_after_seconds", retry)
}
