package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type WorkspaceProvider interface {
	Create(context.Context, domain.Resource) (domain.WorktreeSpec, error)
	ObserveCreated(context.Context, domain.Resource) (domain.WorktreeSpec, error)
}
