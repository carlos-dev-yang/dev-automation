package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type RemoteCommitReader interface {
	ReadCommit(context.Context, domain.RemoteCommitRequest) (domain.RemoteCommitObservation, error)
}
