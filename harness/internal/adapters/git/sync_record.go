package git

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// InspectSyncRemote validates local identity and transport configuration. It
// does not write Git config, contact a server, or assert branch protection.
func (c *Client) InspectSyncRemote(ctx context.Context, p domain.Project, r domain.SyncRemoteRegistration) error {
	if !r.Valid() || p.ID != r.ProjectID {
		return domain.ErrInvalidRequest
	}
	root, common, err := c.identity(ctx, p.RepoPath)
	if err != nil {
		return err
	}
	if root != p.RepoPath || common != p.CommonDir {
		return domain.ErrConflict
	}
	_, err = c.remotePreflight(ctx, root, r.Endpoint, r.StableRef)
	return err
}
func (c *Client) syncRecord(ctx context.Context, r domain.SyncRecord) error {
	if err := r.Command.Validate(); err != nil {
		return err
	}
	if r.RunID == "" || r.EffectID == "" || r.Actor == "" || r.Actor != r.Remote.Owner || r.Actor != r.Project.Owner || r.Remote.PolicyVersion != "sync-v1" || r.Command.RemoteID != r.Remote.Registration.ID || r.TargetRef != "refs/heads/codex/"+string(r.RunID) || r.TargetRef == r.Remote.Registration.StableRef || r.TargetRef == r.Project.StableRef {
		return domain.ErrConflict
	}
	return c.InspectSyncRemote(ctx, r.Project, r.Remote.Registration)
}
func (c *Client) SyncCommit(ctx context.Context, r domain.SyncRecord) (domain.RemoteRefObservation, error) {
	if err := c.syncRecord(ctx, r); err != nil {
		return domain.RemoteRefObservation{}, &domain.SyncNotSent{Cause: err}
	}
	return c.PushCommit(ctx, string(r.EffectID), r.Project.RepoPath, r.Remote.Registration.Endpoint, r.TargetRef, r.Command.CandidateOID)
}
func (c *Client) ObserveSync(ctx context.Context, r domain.SyncRecord) (domain.RemoteRefObservation, error) {
	if err := c.syncRecord(ctx, r); err != nil {
		return domain.RemoteRefObservation{}, err
	}
	return c.ObserveRemoteRef(ctx, r.Project.RepoPath, r.Remote.Registration.Endpoint, r.TargetRef)
}
