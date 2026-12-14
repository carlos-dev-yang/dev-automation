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

func TestOwnedRetirementWithIgnoredDependencies(t *testing.T) {
	p, g, repo := fixture(t)
	ctx := t.Context()
	r := resource(t, p, g, repo, "ignored")
	if _, err := p.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "info", "exclude"), []byte("node_modules/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(r.Worktree.Path, "node_modules")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "build"), make([]byte, 2<<20), 0600); err != nil {
		t.Fatal(err)
	}
	r.State = "retiring"
	if err := p.Remove(ctx, "approved", r, r.Worktree.BaseOID); err != nil {
		t.Fatal(err)
	}
	if err := p.ObserveRemoved(ctx, r, r.Worktree.BaseOID); err != nil {
		t.Fatal(err)
	}
	t.Log("ignored file bytes before 2097152, after 0")
}

func TestDisposableSourceCheckpoint(t *testing.T) {
	for _, intent := range []string{"discard", "archive", "pause"} {
		t.Run(intent, func(t *testing.T) {
			p, g, repo := fixture(t)
			ctx := t.Context()
			r := resource(t, p, g, repo, "run-test")
			if _, err := p.Create(ctx, r); err != nil {
				t.Fatal(err)
			}
			if intent == "discard" {
				if err := os.WriteFile(filepath.Join(repo, ".git", "info", "exclude"), []byte("cache/\n"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(r.Worktree.Path, "cache"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(r.Worktree.Path, "cache", "ignored"), []byte("generated"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(r.Worktree.Path, "source.txt")
			if err := os.WriteFile(path, []byte("uncommitted"), 0600); err != nil {
				t.Fatal(err)
			}
			r.State = "retiring"
			if intent != "discard" {
				if _, err := p.Dispose(ctx, r, intent, 1, nil); err == nil {
					t.Fatal("undeclared source silently removed")
				}
			}
			cp, err := p.Dispose(ctx, r, intent, 1, []string{"source.txt"})
			if err != nil {
				t.Fatal(err)
			}
			again, err := p.Dispose(ctx, r, intent, 1, []string{"source.txt"})
			if err != nil || cp != again {
				t.Fatal(again, err)
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("tree remains")
			}
			if intent == "discard" {
				if cp.OID != "" {
					t.Fatal(cp)
				}
				return
			}
			restored, err := p.RestoreCheckpoint(ctx, r, cp)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(restored, "source.txt"))
			if err != nil || string(raw) != "uncommitted" {
				t.Fatal(err)
			}
		})
	}
}
