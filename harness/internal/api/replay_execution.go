package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

func (s *Service) replayExecutionAdmin(ctx context.Context, action string, r *EvolutionRequest, actor string) (any, error) {
	if r.Case != nil || r.Review != nil || r.Proposal != nil || r.ReplayPlan != nil || r.ProjectID != "" || r.AfterID != "" || r.AfterVersion != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "start-replay" {
		if r.ID != "" || r.ReplayStart == nil {
			return nil, domain.ErrInvalidRequest
		}
		result, err := s.kernel.StartReplay(ctx, actor, *r.ReplayStart)
		if err == nil && s.wake != nil {
			s.wake()
		}
		return result, err
	}
	if r.ReplayStart != nil || strings.TrimSpace(r.ID) == "" || len(r.ID) > 256 {
		return nil, domain.ErrInvalidRequest
	}
	switch action {
	case "read-replay-execution":
		return s.kernel.ReadReplayExecution(ctx, actor, r.ID)
	case "collect-replay":
		return s.kernel.CollectReplay(ctx, actor, r.ID)
	case "cancel-replay":
		result, err := s.kernel.CancelReplay(ctx, actor, r.ID)
		if err == nil && s.wake != nil {
			s.wake()
		}
		return result, err
	default:
		return nil, domain.ErrUnsupported
	}
}
