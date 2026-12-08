package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type RemoteCheckReader interface {
	ReadCheck(context.Context, domain.RemoteCheckRequest) (domain.RemoteCheckObservation, error)
}
