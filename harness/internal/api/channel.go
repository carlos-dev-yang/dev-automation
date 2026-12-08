package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// These are authenticated operator controls for enrollment and trusted gateway
// ingestion. They do not expose an unauthenticated provider webhook.
func (s *Service) channelAdmin(ctx context.Context, action string, req AdminRequest, actor string) (any, error) {
	switch action {
	case "receive-channel-control":
		if req.ChannelControl == nil {
			return nil, domain.ErrInvalidRequest
		}
		r, err := s.kernel.ApplyChannelControl(ctx, actor, *req.ChannelControl)
		if err == nil {
			s.signal()
		}
		return r, err
	case "set-channel-binding":
		if req.ChannelBinding == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.SetChannelBinding(ctx, actor, *req.ChannelBinding)
	case "read-channel-binding":
		if req.ChannelIdentity == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ReadChannelBinding(ctx, actor, *req.ChannelIdentity)
	case "receive-channel-goal":
		if req.ChannelGoal == nil {
			return nil, domain.ErrInvalidRequest
		}
		r, err := s.kernel.SubmitChannelGoal(ctx, actor, *req.ChannelGoal)
		if err == nil {
			s.signal()
		}
		return r, err
	default:
		return nil, domain.ErrInvalidRequest
	}
}
