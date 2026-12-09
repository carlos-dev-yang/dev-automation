package api

import (
	"context"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) caseAdmin(ctx context.Context, action string, r *EvolutionRequest, actor string) (any, error) {
	if r.ReplayStart != nil || r.AfterVersion != 0 || r.Review != nil || r.Proposal != nil || r.ReplayPlan != nil {
		return nil, domain.ErrInvalidRequest
	}
	if action == "create-case" {
		if r.ID != "" || r.AfterID != "" || r.Case == nil || strings.TrimSpace(r.ProjectID) == "" {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.CreateEvolutionCase(ctx, actor, r.ProjectID, *r.Case)
	}
	if r.Case != nil || r.ProjectID != "" || strings.TrimSpace(r.ID) == "" || len(r.ID) > 256 || (r.AfterID != "" && action != "related-cases") {
		return nil, domain.ErrInvalidRequest
	}
	switch action {
	case "read-case":
		return s.kernel.ReadEvolutionCase(ctx, actor, r.ID)
	case "related-cases":
		return s.kernel.ReadRelatedCases(ctx, actor, r.ID, r.AfterID)
	case "prepare-replay":
		return s.kernel.PrepareCaseReplay(ctx, actor, r.ID)
	default:
		return nil, domain.ErrUnsupported
	}
}
