package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type PlanBuilder interface {
	Supports(domain.Run) bool
	ProposePlan(context.Context, domain.Run, domain.WorkspaceID, domain.SourceBinding) (domain.Plan, error)
}
type StableSourceResolver interface {
	ResolveStableCommit(context.Context, domain.Project) (string, error)
}

type PlanningRetryBuilder interface {
	CompilePlanningRetry(context.Context, domain.Run, domain.Plan, domain.PlanningRetrySource) (domain.Plan, error)
}
