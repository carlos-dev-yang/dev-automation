//go:build darwin

package workspace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestOwnedBranchRemovalRequiresIntegrationAndDoesNotDeleteReusedName(t *testing.T) {
	p, g, repo := fixture(t)
	ctx := context.Background()
	r := resource(t, p, g, repo, "branch-cleanup")
	if _, err := p.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "retiring"
	tip := r.Worktree.BaseOID
	integration := domain.LocalIntegration{RunID: r.OwnerRunID, Status: "succeeded", PolicyVersion: "local-ff-v1", ResultingOID: tip, BatchID: "accepted", ContractHash: "approved", Project: domain.Project{RepoID: "r", RepoPath: r.Worktree.RepoPath, CommonDir: r.Worktree.CommonDir, StableRef: "refs/heads/main"}, Command: domain.LocalIntegrationCommand{StableRef: "refs/heads/main", CandidateOID: tip}, Candidate: domain.Candidate{Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: tip}}}}
	request := domain.BranchRemoval{Resource: r, ExpectedTip: tip, Integration: integration}
	key := "remove_branch:" + r.ID
	if err := p.RemoveBranch(ctx, key, request); err == nil {
		t.Fatal("branch removed before worktree")
	}
	if err := p.Remove(ctx, "remove-worktree", r, tip); err != nil {
		t.Fatal(err)
	}
	wrong := request
	wrong.Integration.Status = "unknown"
	if err := p.RemoveBranch(ctx, key, wrong); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unconfirmed integration allowed deletion", err)
	}
	if err := p.RemoveBranch(ctx, key, request); err != nil {
		t.Fatal(err)
	}
	if err := p.ObserveBranchRemoved(ctx, key, request); err != nil {
		t.Fatal("deletion receipt not recoverable", err)
	}
	if err := g.CreateRef(ctx, "reused-name", repo, r.Worktree.Branch, tip); err != nil {
		t.Fatal(err)
	}
	if err := p.RemoveBranch(ctx, key, request); err == nil {
		t.Fatal("reused branch deleted")
	}
	if actual, err := g.ResolveCommit(ctx, repo, r.Worktree.Branch); err != nil || actual != tip {
		t.Fatal("reused branch lost", actual, err)
	}
}
