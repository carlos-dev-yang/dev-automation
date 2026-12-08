package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type CheckCoverageState interface {
	ReadCheckCoverage(context.Context, domain.RunID, string) (domain.CheckCoverageReceipt, error)
	InsertCheckCoverage(context.Context, domain.CheckCoverageReceipt) (int64, error)
}
