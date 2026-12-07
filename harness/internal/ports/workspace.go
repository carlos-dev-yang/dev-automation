package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type WorkspaceProvider interface {
	Create(context.Context, domain.Resource) (domain.WorktreeSpec, error)
	ObserveCreated(context.Context, domain.Resource) (domain.WorktreeSpec, error)
}

// StableViewProvider is called only after the shared Workspace reservation is
// held by the preparation effect. It does not create a per-request workspace.
type StableViewProvider interface {
	PrepareView(context.Context, domain.StableViewRequest) (domain.StableViewSpec, error)
	ObserveViewPrepared(context.Context, domain.StableViewRequest) (domain.StableViewSpec, error)
	// Only for a durably recorded preflight rejection; never proves an unknown operation unstarted.
	ObserveViewUnstarted(context.Context, domain.StableViewRequest) error
}
