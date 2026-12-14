package workspace

import (
	"context"
	"os"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Remove requires a kernel-issued retirement after preservation. It removes the
// owned worktree only; local branch disposal requires separate integration proof.
func (p *Provider) Remove(ctx context.Context, key string, r domain.Resource, expected string) error {
	return p.remove(ctx, key, r, expected, false)
}
func (p *Provider) remove(ctx context.Context, key string, r domain.Resource, expected string, discard bool) error {
	record, err := p.retirementMarker(r, expected)
	if err != nil {
		return err
	}
	if record.Stage == "removed" {
		return p.ObserveRemoved(ctx, r, expected)
	}
	if record.Stage == "retiring" {
		if err := p.ObserveRemoved(ctx, r, expected); err == nil {
			return p.markRemoved(r, record)
		}
	}
	snapshot, err := p.ownedSnapshot(ctx, r)
	if err != nil {
		return err
	}
	if snapshot.OID != expected || (!discard && snapshot.Dirty) {
		return domain.ErrConflict
	}
	if _, err := checkTree(ctx, r.Worktree.Path, record); err != nil {
		return err
	}
	record.Stage, record.RetirementTip = "retiring", expected
	if err := p.writeMarker(string(r.OwnerRunID), record, false); err != nil {
		return err
	}
	if err := p.git.RemoveOwnedTree(ctx, key, r.Worktree, expected, discard); err != nil {
		return err
	}
	if err := p.ObserveRemoved(ctx, r, expected); err != nil {
		return err
	}
	return p.markRemoved(r, record)
}
func (p *Provider) retirementMarker(r domain.Resource, expected string) (marker, error) {
	var record marker
	if err := p.validate(r); err != nil {
		return record, err
	}
	if r.State != "retiring" || !gitadapter.ValidOID(expected) {
		return record, domain.ErrConflict
	}
	record, err := p.readMarker(string(r.OwnerRunID))
	if err != nil {
		return record, err
	}
	if record.ResourceID != r.ID || record.Spec != r.Worktree {
		return record, domain.ErrUnauthorized
	}
	if record.Stage == "ready" && record.RetirementTip == "" {
		return record, nil
	}
	if (record.Stage != "retiring" && record.Stage != "removed") || record.RetirementTip != expected {
		return record, domain.ErrConflict
	}
	return record, nil
}
func (p *Provider) markRemoved(r domain.Resource, record marker) error {
	record.Stage = "removed"
	return p.writeMarker(string(r.OwnerRunID), record, false)
}
func (p *Provider) ObserveRemoved(ctx context.Context, r domain.Resource, expected string) error {
	record, err := p.retirementMarker(r, expected)
	if err != nil {
		return err
	}
	if record.Stage != "retiring" && record.Stage != "removed" {
		return domain.ErrConflict
	}
	if _, err := os.Lstat(r.Worktree.Path); !os.IsNotExist(err) {
		return domain.ErrConflict
	}
	repo, err := p.git.Snapshot(ctx, r.Worktree.RepoPath)
	if err != nil {
		return err
	}
	if repo.Path != r.Worktree.RepoPath || repo.CommonDir != r.Worktree.CommonDir {
		return domain.ErrConflict
	}
	trees, err := p.git.Worktrees(ctx, r.Worktree.RepoPath)
	if err != nil {
		return err
	}
	for _, tree := range trees {
		if tree.Path == r.Worktree.Path {
			return domain.ErrConflict
		}
	}
	return nil
}
