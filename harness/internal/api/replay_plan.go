package api

import (
	"context"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) replayPlanAdmin(ctx context.Context, action string, r *EvolutionRequest, actor string) (any, error) {
	if r.ReplayStart != nil || r.Case != nil || r.Review != nil || r.Proposal != nil || r.AfterID != "" || r.AfterVersion != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "create-replay-plan" {
		if r.ID != "" || strings.TrimSpace(r.ProjectID) == "" || r.ReplayPlan == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.CreateReplayPlan(ctx, actor, r.ProjectID, *r.ReplayPlan)
	}
	if r.ProjectID != "" || r.ReplayPlan != nil || strings.TrimSpace(r.ID) == "" || len(r.ID) > 256 {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.ReadReplayPlan(ctx, actor, r.ID)
}
