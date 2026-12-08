package api

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) reobserveControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if req.Reobserve == nil || req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	var result domain.ReobservationGrant
	var err error
	switch action {
	case "observe_merge":
		result, err = s.kernel.RequestMergeObservation(ctx, req.RunID, p.Actor, *req.Reobserve)
	case "observe_acceptance":
		result, err = s.kernel.RequestAcceptanceObservation(ctx, req.RunID, p.Actor, *req.Reobserve)
	case "observe_sync":
		result, err = s.kernel.RequestSyncObservation(ctx, req.RunID, p.Actor, *req.Reobserve)
	case "observe_pr_creation":
		result, err = s.kernel.RequestPRCreationObservation(ctx, req.RunID, p.Actor, *req.Reobserve)
	default:
		result, err = s.kernel.RequestLocalObservation(ctx, req.RunID, p.Actor, *req.Reobserve)
	}
	if err == nil {
		s.signal()
	}
	return result, err
}
