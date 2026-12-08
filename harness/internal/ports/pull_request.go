package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// PRReader observes one known PR. Creation, checks, policy and merge are separate
// capabilities and cannot be inferred from successful reads.
type PRReader interface {
	ReadPR(context.Context, domain.PRReadRequest) (domain.PRObservation, error)
}
