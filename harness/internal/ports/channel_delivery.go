package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ChannelDeliveryAuthority interface {
	ReadChannelDelivery(context.Context, string, string) (domain.ChannelDelivery, error)
	BeginChannelDelivery(context.Context, string, string, int64) (domain.ChannelDelivery, error)
	RecordChannelDelivery(context.Context, string, string, domain.ChannelDeliveryObservation) (domain.ChannelDelivery, error)
}

type ChannelSender interface {
	// CheckDelivery is a local preflight; it neither sends nor allocates authority.
	CheckDelivery(domain.ChannelDelivery) error
	// Send must honor context and perform at most one external send per call.
	Send(context.Context, domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error)
}

type ChannelDeliveryDispatcher interface {
	Dispatch(context.Context, string, string, int64) (domain.ChannelDelivery, error)
}

type ChannelNotificationAuthority interface {
	MaterializeChannelNotifications(context.Context, string, string) (domain.ChannelNotificationResult, error)
	CollectChannelNotifications(context.Context, string, string) ([]domain.ChannelDelivery, error)
}
