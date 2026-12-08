package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) checkCoverageControl(ctx context.Context, action string, r ControlRequest, p Principal) (any, error) {
	if r.Version != 0 || r.DecisionID != "" || r.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "check_observation" {
		if r.CheckObservation == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ReadRequiredCheckObservation(ctx, r.RunID, p.Actor, r.CheckObservation.CommandID)
	}
	if r.CheckCoverage == nil {
		return nil, domain.ErrInvalidRequest
	}
	if action == "observe_server_checks" {
		return s.kernel.ObserveServerChecks(ctx, r.RunID, p.Actor, *r.CheckCoverage)
	}
	return s.kernel.ObserveRequiredChecks(ctx, r.RunID, p.Actor, *r.CheckCoverage)
}
