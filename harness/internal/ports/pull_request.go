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

// PRFinder performs a bounded read-only reconciliation. Only a complete empty
// search returns nil,nil; ambiguity/inaccessibility is an error, never absence.
type PRFinder interface {
	FindPR(context.Context, domain.PRLookupRequest) (*domain.PRObservation, error)
}

// PRDraftCreator may perform one POST after bounded preflight. Errors after
// dispatch require observation; they never authorize another call to CreateDraft.
type PRDraftCreator interface {
	CreateDraft(context.Context, domain.PRDraftRequest) (domain.PRCreateResult, error)
}

// PRManagement supplies the capabilities used by the single creation driver.
type PRManagement interface {
	PRReader
	PRFinder
	PRDraftCreator
}
