package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ProtectionReader interface {
	BranchProtectionReader
	BranchRulesReader
	RulesetReader
}
type ProtectionObservationState interface {
	ReadProtectionObservation(context.Context, domain.ProtectionObservationQuery) (domain.ProtectionObservation, error)
	InsertProtectionObservation(context.Context, domain.ProtectionObservation) (int64, error)
}
