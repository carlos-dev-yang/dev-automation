package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ResultPreserver interface {
	DescribePreservation(string, domain.Resource) (domain.PreservationSpec, error)
	Preserve(context.Context, domain.WorktreePreservation) (domain.PreservedResult, error)
	ObservePreserved(context.Context, domain.WorktreePreservation) (domain.PreservedResult, error)
}
type WorkspaceRemover interface {
	Remove(context.Context, string, domain.Resource, string) error
	ObserveRemoved(context.Context, domain.Resource, string) error
}

// BranchRemover is a separate capability from removing the working directory.
type BranchRemover interface {
	RemoveBranch(context.Context, string, domain.BranchRemoval) error
	ObserveBranchRemoved(context.Context, string, domain.BranchRemoval) error
}
