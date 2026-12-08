package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) prCreationControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "cancel_pr_creation" {
		if req.Version <= 0 {
			return nil, domain.ErrInvalidRequest
		}
		result, err := s.kernel.CancelPRCreation(ctx, req.RunID, p.Actor, req.Version)
		if err == nil {
			s.signal()
		}
		return result, err
	}
	if req.Version != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "pr_creation_status" {
		return s.kernel.ReadPRCreation(ctx, req.RunID, p.Actor)
	}
	if req.PRCreate == nil {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RequestPRCreation(ctx, req.RunID, p.Actor, *req.PRCreate)
	if err == nil {
		s.signal()
	}
	return result, err
}
