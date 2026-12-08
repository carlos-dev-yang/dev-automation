package ports

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type CommitSignalsReader interface {
	ReadCommitSignals(context.Context, domain.CommitSignalsRequest) (domain.CommitSignals, error)
}

type PRCheckTargetReader interface {
	ReadPRCheckTarget(context.Context, domain.PRCheckTargetRequest) (domain.PRCheckTargetObservation, error)
}
