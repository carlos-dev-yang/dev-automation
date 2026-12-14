package workspace

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"path/filepath"
)

// Dispose accepts only an exclusive, already retired workspace. The external
// marker journals the pinned HEAD before the first destructive operation.
func (p *Provider) Dispose(ctx context.Context, r domain.Resource, intent string, version int64, paths []string) (domain.Checkpoint, error) {
	var cp domain.Checkpoint
	if err := p.validate(r); err != nil {
		return cp, err
	}
	if r.State != "retiring" || version <= 0 || (intent != "discard" && intent != "archive" && intent != "pause") {
		return cp, domain.ErrInvalidRequest
	}
	name := string(r.OwnerRunID)
	m, err := p.readMarker(name)
	if err != nil || m.Spec != r.Worktree || m.ResourceID != r.ID {
		return cp, domain.ErrConflict
	}
	if m.Disposition == nil {
		if m.Stage != "ready" {
			return cp, domain.ErrConflict
		}
		snap, err := p.ownedSnapshot(ctx, r)
		if err != nil {
			return cp, err
		}
		size, err := checkTree(ctx, snap.Path, m)
		if err != nil {
			return cp, err
		}
		cp = domain.Checkpoint{Intent: intent, Version: version, Tip: snap.OID, Bytes: size}
		if intent != "discard" && (intent == "pause" || snap.Dirty || snap.OID != r.Worktree.BaseOID) {
			cp.OID, err = p.git.CheckpointCommit(ctx, snap, r.Worktree.BaseOID, paths)
			if err != nil {
				return cp, err
			}
			cp.Ref = "refs/heads/codex/checkpoints/" + name
		}
		m.Disposition = &cp
		if err := p.writeMarker(name, m, false); err != nil {
			return cp, err
		}
	}
	cp = *m.Disposition
	if cp.Intent != intent || cp.Version != version {
		return cp, domain.ErrConflict
	}
	if cp.OID != "" {
		if err := p.pinCheckpoint(ctx, r, m, cp); err != nil {
			return cp, err
		}
	}
	if err := p.remove(ctx, "dispose:"+name, r, cp.Tip, intent == "discard" || cp.OID != ""); err != nil {
		return cp, err
	}
	return cp, p.dropDisposedBranch(ctx, r, cp)
}
func (p *Provider) pinCheckpoint(ctx context.Context, r domain.Resource, m marker, cp domain.Checkpoint) error {
	w := r.Worktree
	absent, err := p.git.RefAbsent(ctx, w.RepoPath, cp.Ref)
	if err != nil {
		return err
	}
	if absent && m.Stage == "ready" {
		if err := p.git.CreateRef(ctx, "checkpoint:"+string(r.OwnerRunID), w.RepoPath, cp.Ref, cp.OID); err != nil {
			return err
		}
	}
	tip, err := p.git.ResolveReference(ctx, w.RepoPath, cp.Ref)
	if err != nil || tip != cp.OID {
		return domain.ErrConflict
	}
	if m.Stage != "ready" && p.ObserveRemoved(ctx, r, cp.Tip) == nil {
		return nil
	}
	if _, err := p.ownedSnapshot(ctx, r); err != nil {
		return err
	}
	return p.git.VerifyCheckpoint(ctx, w.Path, cp.OID)
}
func (p *Provider) dropDisposedBranch(ctx context.Context, r domain.Resource, cp domain.Checkpoint) error {
	if err := p.ObserveRemoved(ctx, r, cp.Tip); err != nil {
		return err
	}
	m, err := p.retirementMarker(r, cp.Tip)
	if err != nil || m.Disposition == nil || *m.Disposition != cp {
		return domain.ErrConflict
	}
	w := r.Worktree
	key := "dispose-branch:" + string(r.OwnerRunID)
	if m.BranchRemovalKey == "" {
		m.BranchRemovalKey = key
		if err := p.writeMarker(string(r.OwnerRunID), m, false); err != nil {
			return err
		}
		if err := p.git.DeleteRef(ctx, key, w.RepoPath, w.Branch, cp.Tip); err != nil {
			return err
		}
	}
	absent, err := p.git.RefAbsent(ctx, w.RepoPath, w.Branch)
	if err != nil || !absent || m.BranchRemovalKey != key {
		return domain.ErrConflict
	}
	return nil
}

// RestoreCheckpoint uses a new detached tree. The owner decides how to continue
// without inheriting any prior verdict, credentials or execution authority.
func (p *Provider) RestoreCheckpoint(ctx context.Context, r domain.Resource, cp domain.Checkpoint) (string, error) {
	if err := p.validate(r); err != nil {
		return "", err
	}
	name := string(r.OwnerRunID)
	m, err := p.readMarker(name)
	if err != nil || m.ResourceID != r.ID || m.Spec != r.Worktree || m.Stage != "removed" || m.Disposition == nil || *m.Disposition != cp || cp.OID == "" {
		return "", domain.ErrConflict
	}
	oid, err := p.git.ResolveReference(ctx, r.Worktree.RepoPath, cp.Ref)
	if err != nil || oid != cp.OID {
		return "", domain.ErrConflict
	}
	path := filepath.Join(p.path, "restore-"+name)
	if err := p.git.AddWorktree(ctx, "resume:"+name, r.Worktree.RepoPath, path, oid, true); err != nil {
		return "", err
	}
	snap, err := p.git.Snapshot(ctx, path)
	if err != nil || snap.CommonDir != r.Worktree.CommonDir || snap.Branch != "" || snap.OID != cp.OID || snap.Dirty {
		return "", domain.ErrConflict
	}
	return path, nil
}

// PublishCheckpoint dispatches at most once. Replays only observe and verify.
func (p *Provider) PublishCheckpoint(ctx context.Context, project domain.Project, remote domain.SyncRemote, r domain.Resource, cp domain.Checkpoint, declared []string, issue, published bool) error {
	if err := p.validate(r); err != nil {
		return err
	}
	m, err := p.readMarker(string(r.OwnerRunID))
	if err != nil || m.Spec != r.Worktree || m.ResourceID != r.ID || m.Stage != "removed" || m.Disposition == nil || *m.Disposition != cp || cp.Ref != "refs/heads/codex/checkpoints/"+string(r.OwnerRunID) {
		return domain.ErrConflict
	}
	reg := remote.Registration
	if remote.Owner != project.Owner || remote.PolicyVersion != "sync-v1" || project.RepoPath != r.Worktree.RepoPath || project.StableRef == cp.Ref || reg.StableRef == cp.Ref {
		return domain.ErrUnauthorized
	}
	if err := p.git.InspectSyncRemote(ctx, project, reg); err != nil {
		return err
	}
	// A durable receipt permits read-only replay even after local pruning.
	if published {
		return p.git.VerifyRemoteCheckpoint(ctx, project.RepoPath, reg.Endpoint, cp.Ref, cp.OID)
	}
	oid, err := p.git.ResolveReference(ctx, project.RepoPath, cp.Ref)
	if err != nil || oid != cp.OID {
		return domain.ErrConflict
	}
	if err := p.git.CheckCheckpoint(ctx, project.RepoPath, r.Worktree.BaseOID, cp.OID, declared); err != nil {
		return err
	}
	seen, err := p.git.ObserveRemoteRef(ctx, project.RepoPath, reg.Endpoint, cp.Ref)
	if err != nil {
		return err
	}
	if !seen.Exists && issue {
		seen, err = p.git.PushCommit(ctx, "publish-checkpoint:"+string(r.OwnerRunID), project.RepoPath, reg.Endpoint, cp.Ref, cp.OID)
		if err != nil {
			return err
		}
	}
	if !seen.Exists || seen.OID != cp.OID {
		return domain.ErrConflict
	}
	return p.git.VerifyRemoteCheckpoint(ctx, project.RepoPath, reg.Endpoint, cp.Ref, cp.OID)
}

// RecoverCheckpoint is invoked only by a new explicit owner request referencing
// the previously verified publication. No network fallback on ordinary resume.
func (p *Provider) RecoverCheckpoint(ctx context.Context, project domain.Project, remote domain.SyncRemote, r domain.Resource, cp domain.Checkpoint, paths []string) error {
	if err := p.validate(r); err != nil {
		return err
	}
	name := string(r.OwnerRunID)
	m, err := p.readMarker(name)
	if err != nil || m.Spec != r.Worktree || m.ResourceID != r.ID || m.Stage != "removed" || m.Disposition == nil || *m.Disposition != cp || cp.Ref != "refs/heads/codex/checkpoints/"+name {
		return domain.ErrConflict
	}
	if remote.Owner != project.Owner || remote.PolicyVersion != "sync-v1" || project.RepoPath != r.Worktree.RepoPath || project.StableRef == cp.Ref || remote.Registration.StableRef == cp.Ref {
		return domain.ErrUnauthorized
	}
	if err := p.git.InspectSyncRemote(ctx, project, remote.Registration); err != nil {
		return err
	}
	absent, err := p.git.RefAbsent(ctx, project.RepoPath, cp.Ref)
	if err != nil || !absent {
		return domain.ErrConflict
	}
	if err := p.git.RestoreRemoteCheckpoint(ctx, project.RepoPath, remote.Registration.Endpoint, cp.Ref, cp.OID); err != nil {
		return err
	}
	if err := p.git.CheckCheckpoint(ctx, project.RepoPath, r.Worktree.BaseOID, cp.OID, paths); err != nil {
		return err
	}
	return p.git.CreateRef(ctx, "recover-checkpoint:"+name, project.RepoPath, cp.Ref, cp.OID)
}

// RetirePublishedRef is called only by the writer of the durable receipt.
// A later retry must not remove a ref recreated for recovery.
func (p *Provider) RetirePublishedRef(ctx context.Context, r domain.Resource, cp domain.Checkpoint) error {
	if err := p.validate(r); err != nil {
		return err
	}
	name := string(r.OwnerRunID)
	m, err := p.readMarker(name)
	if err != nil || m.Spec != r.Worktree || m.ResourceID != r.ID || m.Stage != "removed" || m.Disposition == nil || *m.Disposition != cp || cp.Ref != "refs/heads/codex/checkpoints/"+name {
		return domain.ErrConflict
	}
	return p.git.DeleteRef(ctx, "retire-checkpoint:"+name, r.Worktree.RepoPath, cp.Ref, cp.OID)
}
