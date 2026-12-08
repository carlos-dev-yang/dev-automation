package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) ReadRunEvents(ctx context.Context, id domain.RunID, query domain.RunEventQuery, p Principal) (domain.RunEventPage, error) {
	if p.Actor == "" || p.AttemptToken != "" {
		return domain.RunEventPage{}, domain.ErrUnauthorized
	}
	if s.kernel == nil {
		return domain.RunEventPage{}, ErrKernelUnavailable
	}
	return s.kernel.ReadRunEvents(ctx, id, p.Actor, query)
}

func (s *Service) runEventsControl(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.Events == nil || req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	return s.ReadRunEvents(ctx, req.RunID, *req.Events, p)
}
