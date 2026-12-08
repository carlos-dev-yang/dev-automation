package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type BranchProtectionReader interface {
	ReadBranchProtection(context.Context, domain.BranchProtectionRequest) (domain.BranchProtectionObservation, error)
}
