package api

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) mergeControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "cancel_merge" {
		if req.Version <= 0 {
			return nil, domain.ErrInvalidRequest
		}
		result, err := s.kernel.CancelPRMerge(ctx, req.RunID, p.Actor, req.Version)
		if err == nil {
			s.signal()
		}
		return result, err
	}
	if req.Version != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "merge_status" {
		return s.kernel.ReadPRMerge(ctx, req.RunID, p.Actor)
	}
	if req.PRMerge == nil {
		return nil, domain.ErrInvalidRequest
	}
	if action == "accept_pr_ready" {
		result, err := s.kernel.AcceptPRReady(ctx, req.RunID, p.Actor, *req.PRMerge)
		if err == nil {
			s.signal()
		}
		return result, err
	}
	result, err := s.kernel.RequestPRMerge(ctx, req.RunID, p.Actor, *req.PRMerge)
	if err == nil {
		s.signal()
	}
	return result, err
}
