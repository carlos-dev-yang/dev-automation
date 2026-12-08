package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// PRMerger sends at most one non-bypassing request. A nil error acknowledges
// submission only; actual merging is confirmed through independent PR facts.
type PRMerger interface {
	RequestMerge(context.Context, domain.PRMergeRequest) error
}
