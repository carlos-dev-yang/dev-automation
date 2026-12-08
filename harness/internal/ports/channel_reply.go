package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ChannelReplyAuthority interface {
	ReadChannelReply(context.Context, string, string) (domain.ChannelReply, error)
	BeginChannelReply(context.Context, string, string, int64) (domain.ChannelReply, error)
	RecordChannelReply(context.Context, string, string, domain.ChannelDeliveryObservation) (domain.ChannelReply, error)
}
type ChannelReplySender interface {
	CheckReply(domain.ChannelReply) error
	SendReply(context.Context, domain.ChannelReply) (domain.ChannelDeliveryObservation, error)
}
type ChannelReplyDispatcher interface {
	DispatchReply(context.Context, string, string, int64) (domain.ChannelReply, error)
}

type ChannelReplyCollector interface {
	CollectChannelReplies(context.Context, string, string) ([]domain.ChannelReply, error)
}
