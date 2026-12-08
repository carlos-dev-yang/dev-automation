package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) prControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if action == "create_pr" || action == "pr_creation_status" || action == "cancel_pr_creation" {
		return s.prCreationControl(ctx, action, req, p)
	}
	if req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "pr_history" {
		var after int64
		if req.PRHistory != nil {
			after = req.PRHistory.AfterSequence
		}
		return s.kernel.PRHistory(ctx, req.RunID, p.Actor, after)
	}
	if req.PRObserve == nil {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.ObservePR(ctx, req.RunID, p.Actor, *req.PRObserve)
}
