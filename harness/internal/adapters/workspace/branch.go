package workspace

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"reflect"
)

func (p *Provider) branchProof(ctx context.Context, key string, r domain.BranchRemoval) (marker, error) {
	var empty marker
	resource := r.Resource
	if key != "remove_branch:"+resource.ID {
		return empty, domain.ErrConflict
	}
	project, local, err := branchIntegrationProject(r)
	if err != nil {
		return empty, err
	}
	if project.RepoPath != resource.Worktree.RepoPath || project.CommonDir != resource.Worktree.CommonDir || project.StableRef == resource.Worktree.Branch {
		return empty, domain.ErrConflict
	}
	if err := p.ObserveRemoved(ctx, resource, r.ExpectedTip); err != nil {
		return empty, err
	}
	trees, err := p.git.Worktrees(ctx, resource.Worktree.RepoPath)
	if err != nil {
		return empty, err
	}
	for _, tree := range trees {
		if tree.Branch == resource.Worktree.Branch {
			return empty, domain.ErrConflict
		}
	}
	record, err := p.retirementMarker(resource, r.ExpectedTip)
	if err != nil {
		return empty, err
	}
	if local {
		contains, err := p.git.RefContains(ctx, resource.Worktree.RepoPath, project.StableRef, r.ExpectedTip)
		if err != nil {
			return empty, err
		}
		if !contains {
			return empty, domain.ErrConflict
		}
	}
	return record, nil
}
func (p *Provider) RemoveBranch(ctx context.Context, key string, r domain.BranchRemoval) error {
	record, err := p.branchProof(ctx, key, r)
	if err != nil {
		return err
	}
	// Once issued, a surviving/recreated name is never deleted again under this
	// receipt. Observation must establish absence; a fresh user decision is needed
	// when the original removal could not be distinguished from name reuse.
	if record.BranchRemovalKey != "" {
		return p.ObserveBranchRemoved(ctx, key, r)
	}
	tip, err := p.git.ResolveCommit(ctx, r.Resource.Worktree.RepoPath, r.Resource.Worktree.Branch)
	if err != nil {
		return err
	}
	if tip != r.ExpectedTip {
		return domain.ErrConflict
	}
	record.BranchRemovalKey = key
	if err := p.writeMarker(string(r.Resource.OwnerRunID), record, false); err != nil {
		return err
	}
	if err := p.git.DeleteRef(ctx, key, r.Resource.Worktree.RepoPath, r.Resource.Worktree.Branch, r.ExpectedTip); err != nil {
		return err
	}
	return p.ObserveBranchRemoved(ctx, key, r)
}
func (p *Provider) ObserveBranchRemoved(ctx context.Context, key string, r domain.BranchRemoval) error {
	record, err := p.branchProof(ctx, key, r)
	if err != nil {
		return err
	}
	if record.BranchRemovalKey != key {
		return domain.ErrConflict
	}
	absent, err := p.git.RefAbsent(ctx, r.Resource.Worktree.RepoPath, r.Resource.Worktree.Branch)
	if err != nil {
		return err
	}
	if !absent {
		return domain.ErrConflict
	}
	return nil
}

func branchIntegrationProject(r domain.BranchRemoval) (domain.Project, bool, error) {
	if remote := r.RemoteIntegration; remote != nil {
		if !reflect.DeepEqual(r.Integration, domain.LocalIntegration{}) || !remote.Confirmed() || remote.RunID != r.Resource.OwnerRunID || remote.Link.Candidate.Target.Commit.OID != r.ExpectedTip {
			return domain.Project{}, false, domain.ErrConflict
		}
		// The remote result tree/parents were confirmed before this cleanup grant.
		// A local stable ref need not contain a squash result or have been fetched.
		return remote.Project, false, nil
	}
	i := r.Integration
	if i.RunID != r.Resource.OwnerRunID || i.Status != "succeeded" || i.PolicyVersion != "local-ff-v1" || i.ResultingOID != r.ExpectedTip || i.Command.CandidateOID != r.ExpectedTip || i.BatchID == "" || i.ContractHash == "" || i.Project.StableRef != i.Command.StableRef {
		return domain.Project{}, true, domain.ErrConflict
	}
	if !i.Candidate.Target.Valid() || i.Candidate.Target.Kind != domain.TargetCommit || i.Candidate.Target.Commit.OID != r.ExpectedTip || i.Candidate.Target.Commit.RepoID != i.Project.RepoID {
		return domain.Project{}, true, domain.ErrConflict
	}
	return i.Project, true, nil
}
