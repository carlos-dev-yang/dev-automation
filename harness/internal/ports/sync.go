package ports

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type SyncRemoteInspector interface {
	InspectSyncRemote(context.Context, domain.Project, domain.SyncRemoteRegistration) error
}
type GitSync interface {
	SyncCommit(context.Context, domain.SyncRecord) (domain.RemoteRefObservation, error)
	ObserveSync(context.Context, domain.SyncRecord) (domain.RemoteRefObservation, error)
}
