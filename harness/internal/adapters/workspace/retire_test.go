//go:build darwin

package workspace_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRetirementRemovesOnlyOwnedCleanWorktreeAndRetainsUnmergedBranch(t *testing.T) {
	p, g, repo := fixture(t)
	ctx := context.Background()
	r := resource(t, p, g, repo, "retire-run")
	if _, err := p.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "retiring"
	foreign := r
	foreign.Worktree.OwnerToken = "foreign"
	if err := p.Remove(ctx, "foreign", foreign, r.Worktree.BaseOID); err == nil {
		t.Fatal("foreign owner removed worktree")
	}
	if err := os.WriteFile(filepath.Join(r.Worktree.Path, "uncommitted.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(ctx, "dirty", r, r.Worktree.BaseOID); err == nil {
		t.Fatal("dirty worktree removed")
	}
	if err := os.Remove(filepath.Join(r.Worktree.Path, "uncommitted.txt")); err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(ctx, "remove", r, r.Worktree.BaseOID); err != nil {
		t.Fatal(err)
	}
	if err := p.ObserveRemoved(ctx, r, r.Worktree.BaseOID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(r.Worktree.Path); !os.IsNotExist(err) {
		t.Fatal("worktree path retained")
	}
	tip, err := g.ResolveCommit(ctx, repo, r.Worktree.Branch)
	if err != nil || tip != r.Worktree.BaseOID {
		t.Fatal("unmerged result branch deleted")
	}
	if err := p.Remove(ctx, "recovery", r, r.Worktree.BaseOID); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.Worktree.Path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Worktree.Path, "user-data"), []byte("new owner"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(ctx, "reused-path", r, r.Worktree.BaseOID); err == nil {
		t.Fatal("recreated path adopted for deletion")
	}
	if _, err := os.Stat(filepath.Join(r.Worktree.Path, "user-data")); err != nil {
		t.Fatal("new occupant lost")
	}
}
