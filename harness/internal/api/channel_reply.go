package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type ChannelReplyRequest struct {
	ReplyID string `json:"reply_id"`
	Version int64  `json:"version,omitempty"`
}

func WithChannelReplyDispatcher(dispatcher ports.ChannelReplyDispatcher) ManagedOption {
	return func(s *Service) { s.channelReply = dispatcher }
}

func (r ChannelReplyRequest) valid(action string) bool {
	if r.ReplyID == "" {
		return false
	}
	switch action {
	case "read-channel-reply", "channel-reply-history":
		return r.Version == 0
	case "dispatch-channel-reply", "recover-channel-reply", "cancel-channel-reply":
		return r.Version > 0
	default:
		return false
	}
}

func (s *Service) channelReplyAdmin(ctx context.Context, action string, request *ChannelReplyRequest, actor string) (any, error) {
	if request == nil || !request.valid(action) {
		return nil, domain.ErrInvalidRequest
	}
	r := *request
	switch action {
	case "read-channel-reply":
		return s.kernel.ReadChannelReply(ctx, actor, r.ReplyID)
	case "channel-reply-history":
		return s.kernel.ReadChannelReplyHistory(ctx, actor, r.ReplyID)
	case "recover-channel-reply":
		return s.kernel.RecoverChannelReply(ctx, actor, r.ReplyID, r.Version)
	case "cancel-channel-reply":
		return s.kernel.CancelChannelReply(ctx, actor, r.ReplyID, r.Version)
	case "dispatch-channel-reply":
		if s.channelReply == nil {
			return nil, domain.ErrUnsupported
		}
		return s.channelReply.DispatchReply(ctx, actor, r.ReplyID, r.Version)
	default:
		return nil, domain.ErrInvalidRequest
	}
}
