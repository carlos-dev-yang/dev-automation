package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type BranchRulesReader interface {
	ReadBranchRules(context.Context, domain.BranchProtectionRequest) (domain.BranchRulesObservation, error)
}
