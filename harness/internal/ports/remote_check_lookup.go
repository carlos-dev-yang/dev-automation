package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type RemoteCheckFinder interface {
	FindCheck(context.Context, domain.RemoteCheckLookupRequest) (*domain.RemoteCheckObservation, error)
}
