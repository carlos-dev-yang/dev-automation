package api

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) syncControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "cancel_sync" {
		if req.Version <= 0 {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.CancelSync(ctx, req.RunID, p.Actor, req.Version)
	}
	if req.Version != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "sync_status" {
		return s.kernel.ReadSync(ctx, req.RunID, p.Actor)
	}
	if req.Sync == nil {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RequestSync(ctx, req.RunID, p.Actor, *req.Sync)
	if err == nil {
		s.signal()
	}
	return result, err
}
