package api

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) acceptanceControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "cancel_acceptance" {
		if req.Version <= 0 {
			return nil, domain.ErrInvalidRequest
		}
		result, err := s.kernel.CancelAcceptancePublication(ctx, req.RunID, p.Actor, req.Version)
		if err == nil {
			s.signal()
		}
		return result, err
	}
	if req.Version != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "acceptance_status" {
		return s.kernel.ReadAcceptancePublication(ctx, req.RunID, p.Actor)
	}
	if req.Acceptance == nil {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RequestAcceptancePublication(ctx, req.RunID, p.Actor, *req.Acceptance)
	if err == nil {
		s.signal()
	}
	return result, err
}
