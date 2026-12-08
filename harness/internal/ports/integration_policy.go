package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type IntegrationPolicyState interface {
	ReadIntegrationPolicy(context.Context, domain.IntegrationPolicyQuery) (domain.IntegrationPolicyRecord, error)
	FindIntegrationPolicyCommand(context.Context, string, string, string) (domain.IntegrationPolicyRecord, error)
	InsertIntegrationPolicy(context.Context, domain.IntegrationPolicyRecord) error
}
