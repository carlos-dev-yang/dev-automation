package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type RuntimeCleaner interface {
	RemoveRuntime(context.Context, domain.RuntimeCleanup) error
	ObserveRuntimeRemoved(context.Context, domain.RuntimeCleanup) error
}
