package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type ChannelDeliveryRequest struct {
	RunID         domain.RunID                       `json:"run_id,omitempty"`
	EventSequence int64                              `json:"event_sequence,omitempty"`
	DeliveryID    string                             `json:"delivery_id,omitempty"`
	Version       int64                              `json:"version,omitempty"`
	Observation   *domain.ChannelDeliveryObservation `json:"observation,omitempty"`
}

func WithChannelDeliveryDispatcher(dispatcher ports.ChannelDeliveryDispatcher) ManagedOption {
	return func(s *Service) { s.channelDelivery = dispatcher }
}

func (r ChannelDeliveryRequest) valid(action string) bool {
	if action == "prepare-channel-delivery" {
		return r.RunID != "" && r.EventSequence > 0 && r.DeliveryID == "" && r.Version == 0 && r.Observation == nil
	}
	if r.RunID != "" || r.EventSequence != 0 || r.DeliveryID == "" {
		return false
	}
	switch action {
	case "read-channel-delivery":
		return r.Version == 0 && r.Observation == nil
	case "record-channel-delivery":
		return r.Version == 0 && r.Observation != nil
	case "dispatch-channel-delivery", "begin-channel-delivery", "recover-channel-delivery", "cancel-channel-delivery":
		return r.Version > 0 && r.Observation == nil
	default:
		return false
	}
}

func (s *Service) channelDeliveryAdmin(ctx context.Context, action string, request *ChannelDeliveryRequest, actor string) (any, error) {
	if request == nil || !request.valid(action) {
		return nil, domain.ErrInvalidRequest
	}
	r := *request
	switch action {
	case "prepare-channel-delivery":
		return s.kernel.PrepareChannelDelivery(ctx, actor, r.RunID, r.EventSequence)
	case "dispatch-channel-delivery":
		if s.channelDelivery == nil {
			return nil, domain.ErrUnsupported
		}
		return s.channelDelivery.Dispatch(ctx, actor, r.DeliveryID, r.Version)
	case "read-channel-delivery":
		return s.kernel.ReadChannelDelivery(ctx, actor, r.DeliveryID)
	case "begin-channel-delivery":
		return s.kernel.BeginChannelDelivery(ctx, actor, r.DeliveryID, r.Version)
	case "record-channel-delivery":
		return s.kernel.RecordChannelDelivery(ctx, actor, r.DeliveryID, *r.Observation)
	case "recover-channel-delivery":
		return s.kernel.RecoverChannelDelivery(ctx, actor, r.DeliveryID, r.Version)
	case "cancel-channel-delivery":
		return s.kernel.CancelChannelDelivery(ctx, actor, r.DeliveryID, r.Version)
	default:
		return nil, domain.ErrInvalidRequest
	}
}
