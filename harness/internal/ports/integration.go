package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type LocalIntegrator interface {
	IntegrateLocal(context.Context, domain.LocalIntegration) (string, error)
	ObserveLocalIntegration(context.Context, domain.LocalIntegration) (string, error)
}
