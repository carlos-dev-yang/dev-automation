package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ExecutionInputProvider interface {
	Prepare(context.Context, domain.InputScope) (domain.ArtifactRef, error)
	Verify(context.Context, domain.ArtifactRef) error
}
