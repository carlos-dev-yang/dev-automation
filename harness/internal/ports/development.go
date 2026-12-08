package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type DevelopmentPlanner interface {
	DevelopmentApprovalMode(context.Context, domain.Run, domain.Plan) (string, error)
	CompileDevelopment(context.Context, domain.Run, domain.Plan, domain.DevelopmentSource) (domain.Plan, error)
}

// DevelopmentRecoveryPlanner proposes provenance; kernel activation issues the revision.
type DevelopmentRecoveryPlanner interface {
	CompileRecovery(context.Context, domain.Run, domain.Plan, domain.DevelopmentRecoverySource) (domain.Plan, error)
}

// AutomaticRecoveryPlanner also derives the fixed lineage for queued preparation.
type AutomaticRecoveryPlanner interface {
	DevelopmentRecoveryPlanner
	RecoverySource(context.Context, domain.Run, domain.Plan, domain.GateFailure) (domain.DevelopmentRecoverySource, error)
}
