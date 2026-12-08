package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) integrationPolicyAdmin(ctx context.Context, action string, req AdminRequest, actor string) (any, error) {
	if action == "set-integration-policy" {
		if req.IntegrationPolicy == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.SetIntegrationPolicy(ctx, actor, *req.IntegrationPolicy)
	}
	if req.IntegrationPolicyQuery == nil {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.ReadIntegrationPolicy(ctx, actor, *req.IntegrationPolicyQuery)
}
