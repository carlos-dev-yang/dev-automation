//go:build darwin

package git_test

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func gitFixture(t *testing.T) (*gitadapter.Client, string, *process.Manager) {
	t.Helper()
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := manager.Close(); err != nil {
			t.Error(err)
		}
	})
	repo := t.TempDir()
	command := func(args ...string) {
		t.Helper()
		output, err := manager.Run(context.Background(), process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 1 << 20})
		if err != nil || !output.ExitKnown || output.ExitCode != 0 {
			t.Fatalf("fixture: %v %+v", err, output)
		}
	}
	command("init", "-b", "main")
	command("config", "user.name", "Fixture")
	command("config", "user.email", "fixture@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("initial\n"), 0600); err != nil {
		t.Fatal(err)
	}
	command("add", "source.txt")
	command("-c", "commit.gpgsign=false", "commit", "-m", "initial")
	client, err := gitadapter.New("/usr/bin/git", manager)
	if err != nil {
		t.Fatal(err)
	}
	return client, repo, manager
}

func TestWorkingChangesIncludeIndexRenameAndUntrackedWithoutCommitting(t *testing.T) {
	client, repo, manager := gitFixture(t)
	ctx := context.Background()
	out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: []string{"mv", "source.txt", "renamed.txt"}, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: time.Second, MaxOutputBytes: 1024})
	if err != nil || out.ExitCode != 0 {
		t.Fatalf("fixture rename: %+v %v", out, err)
	}
	if err := os.WriteFile(filepath.Join(repo, "renamed.txt"), []byte("unstaged edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "outside.go"), []byte("untracked"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := client.Snapshot(ctx, repo)
	if err != nil || !snapshot.Dirty || !slices.Equal(snapshot.ChangedPaths, []string{"outside.go", "renamed.txt", "source.txt"}) {
		t.Fatalf("working changes lost: %+v %v", snapshot, err)
	}
	if domain.ChangesWithinScope(snapshot.ChangedPaths, []string{"renamed.txt", "source.txt"}) {
		t.Fatal("untracked source escaped finalizer eligibility")
	}
}
func TestGitSnapshotDistinguishesDirtyIgnoredAndCommittedTargets(t *testing.T) {
	client, repo, _ := gitFixture(t)
	ctx := context.Background()
	clean, err := client.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if clean.Dirty || len(clean.Ignored) != 0 || clean.OID == "" || clean.CommonDir == "" {
		t.Fatalf("bad initial target: %+v", clean)
	}
	oid, err := client.ResolveCommit(ctx, repo, "refs/heads/main")
	if err != nil || oid != clean.OID {
		t.Fatalf("stable ref: %q %v", oid, err)
	}
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "info", "exclude"), []byte("cache.tmp\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cache.tmp"), []byte("unregistered data"), 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := client.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !changed.Dirty || changed.OID != clean.OID || len(changed.Ignored) != 1 || changed.Ignored[0] != "cache.tmp" {
		t.Fatalf("dirty/ignored invisible: %+v", changed)
	}
	if _, err := client.ResolveCommit(ctx, repo, "--output=bad"); err == nil {
		t.Fatal("option accepted as target")
	}
}
func TestGitWorktreeIdentityAndExpectedOldRefDeletion(t *testing.T) {
	client, repo, _ := gitFixture(t)
	ctx := context.Background()
	base, err := client.ResolveCommit(ctx, repo, "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	branch := "refs/heads/codex/test-run"
	if err := client.CreateRef(ctx, "create-ref", repo, branch, base); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "work")
	if err := client.AddWorktree(ctx, "add-tree", repo, tree, branch, false); err != nil {
		t.Fatal(err)
	}
	original, err := client.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	work, err := client.Snapshot(ctx, tree)
	if err != nil {
		t.Fatal(err)
	}
	if work.CommonDir != original.CommonDir || work.Branch != branch || work.Path == original.Path {
		t.Fatalf("worktree identity: %+v %+v", original, work)
	}
	if err := client.DeleteRef(ctx, "in-use-delete", repo, branch, base); err == nil {
		t.Fatal("mismatched expected tip deleted ref")
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "info", "exclude"), []byte("cache.tmp\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "cache.tmp"), []byte("unregistered ignored data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := client.RemoveWorktree(ctx, "unsafe-remove", repo, tree); err == nil {
		t.Fatal("ignored user data removed")
	}
	if err := os.Remove(filepath.Join(tree, "cache.tmp")); err != nil {
		t.Fatal(err)
	}
	if err := client.RemoveWorktree(ctx, "remove-tree", repo, tree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Fatalf("tree remains: %v", err)
	}
	if err := client.DeleteRef(ctx, "bad-delete", repo, branch, "1111111111111111111111111111111111111111"); err == nil {
		t.Fatal("expected-old mismatch removed branch")
	}
	if err := client.DeleteRef(ctx, "delete-ref", repo, branch, base); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ResolveCommit(ctx, repo, branch); err == nil {
		t.Fatal("deleted ref remains")
	}
}

func TestReviewRefEffectsNeverFollowSymbolicBranchAliases(t *testing.T) {
	for _, action := range []string{"delete", "create"} {
		t.Run(action, func(t *testing.T) {
			client, repo, manager := gitFixture(t)
			ctx := context.Background()
			base, err := client.ResolveCommit(ctx, repo, "refs/heads/main")
			if err != nil {
				t.Fatal(err)
			}
			alias := "refs/heads/codex/alias"
			target := "refs/heads/main"
			if action == "create" {
				target = "refs/heads/unowned"
			}
			output, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: []string{"symbolic-ref", alias, target}, CWD: repo, Timeout: time.Second, MaxOutputBytes: 65536})
			if err != nil || output.ExitCode != 0 || !output.ExitKnown {
				t.Fatalf("symbolic ref fixture: %+v %v", output, err)
			}
			if action == "delete" {
				err = client.DeleteRef(ctx, "delete-alias", repo, alias, base)
			} else {
				err = client.CreateRef(ctx, "create-alias", repo, alias, base)
			}
			if err == nil {
				t.Fatal("symbolic ref redirected effect to another branch")
			}
			still, err := client.ResolveCommit(ctx, repo, "refs/heads/main")
			if err != nil || still != base {
				t.Fatal("stable branch altered")
			}
			if action == "create" {
				if _, err := client.ResolveCommit(ctx, repo, target); err == nil {
					t.Fatal("unowned target created")
				}
			}
		})
	}
}

func TestChangedPathsIncludesBothRenameSidesAndRejectsUnrelatedBase(t *testing.T) {
	client, repo, manager := gitFixture(t)
	ctx := context.Background()
	base, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	command := func(args ...string) {
		t.Helper()
		out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 1 << 20})
		if err != nil || out.ExitCode != 0 {
			t.Fatalf("fixture: %v %+v", err, out)
		}
	}
	command("mv", "source.txt", "renamed.txt")
	command("-c", "commit.gpgsign=false", "commit", "-m", "rename")
	head, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := client.ChangedPaths(ctx, repo, base, head)
	if err != nil || len(paths) != 2 || paths[0] != "renamed.txt" || paths[1] != "source.txt" {
		t.Fatalf("rename scope lost: %v %v", paths, err)
	}
	if domain.ChangesWithinScope(paths, []string{"renamed.txt"}) || !domain.ChangesWithinScope(paths, []string{"source.txt", "renamed.txt"}) {
		t.Fatal("rename scope ignored removed source path")
	}
	command("checkout", "--orphan", "unrelated")
	command("-c", "commit.gpgsign=false", "commit", "-m", "unrelated root")
	unrelated, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ChangedPaths(ctx, repo, base, unrelated); err == nil {
		t.Fatal("unrelated history accepted as bounded change")
	}
}

func TestReviewChangedPathsCannotHideGitlinksThroughRepositoryConfig(t *testing.T) {
	client, repo, manager := gitFixture(t)
	ctx := context.Background()
	base, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	command := func(args ...string) {
		t.Helper()
		out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 1 << 20})
		if err != nil || !out.ExitKnown || out.ExitCode != 0 {
			t.Fatalf("fixture: %v %+v", err, out)
		}
	}
	command("config", "diff.ignoreSubmodules", "all")
	command("update-index", "--add", "--cacheinfo", "160000,"+base+",vendor-module")
	command("-c", "commit.gpgsign=false", "commit", "-m", "gitlink")
	head, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := client.ChangedPaths(ctx, repo, base, head)
	if err != nil || len(paths) != 1 || paths[0] != "vendor-module" || domain.ChangesWithinScope(paths, []string{"source.txt"}) {
		t.Fatalf("gitlink escaped declared scope: %v %v", paths, err)
	}
}
