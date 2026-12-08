package app

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func (r *daemonRuntime) configureReception(service *kernel.Service, channel channelProvider) error {
	config := r.config.ChannelProvider
	if config == nil || !config.ReceiveEnabled {
		return nil
	}
	driver, err := channels.NewReceptionDriver(service, channel, r.config.Operator, config.AccountID, r.dispatcher.Wake)
	if err != nil {
		return err
	}
	r.reception = driver
	return nil
}

func (r *daemonRuntime) startReception(ctx context.Context) {
	if r.reception == nil {
		return
	}
	joined := make(chan struct{})
	r.receptionJoined = joined
	go func() {
		defer close(joined)
		if err := r.reception.Run(ctx); err != nil && ctx.Err() == nil {
			r.reportReception(err)
		}
	}()
}

func (r *daemonRuntime) joinReception(ctx context.Context) error {
	if r.receptionJoined == nil {
		return nil
	}
	select {
	case <-r.receptionJoined:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *daemonRuntime) reportReception(err error) {
	code := api.ErrorResponse("", err).Error.Code
	var retry int64
	var failure *domain.ChannelPollFailure
	if errors.As(err, &failure) {
		code, retry = failure.Code, failure.RetryAfterSeconds
	}
	r.log.Warn("channel reception suspended", "account_id", r.config.ChannelProvider.AccountID, "code", code, "retry_after_seconds", retry)
}
