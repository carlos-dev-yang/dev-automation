package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) protectionAdmin(ctx context.Context, action string, req AdminRequest, actor string) (any, error) {
	if action == "observe-protection" {
		if req.ProtectionObserve == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ObserveIntegrationProtection(ctx, actor, *req.ProtectionObserve)
	}
	if req.ProtectionObservation == nil {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.ReadIntegrationProtection(ctx, actor, *req.ProtectionObservation)
}
