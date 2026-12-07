//go:build darwin

package workspace_test

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/workspace"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func fixture(t *testing.T) (*workspace.Provider, *gitadapter.Client, string) {
	t.Helper()
	ctx := context.Background()
	runner, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runner.Close(); err != nil {
			t.Error(err)
		}
	})
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Fixture"}, {"config", "user.email", "fixture@example.invalid"}, {"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "base"}} {
		out, err := runner.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
		if err != nil || out.ExitCode != 0 || !out.ExitKnown {
			t.Fatalf("fixture Git: %+v %v", out, err)
		}
	}
	client, err := gitadapter.New("/usr/bin/git", runner)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := workspace.Open(t.TempDir(), client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := provider.Close(); err != nil {
			t.Error(err)
		}
	})
	return provider, client, repo
}
func resource(t *testing.T, p *workspace.Provider, g *gitadapter.Client, repo string, run domain.RunID) domain.Resource {
	t.Helper()
	snap, err := g.Snapshot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	path, err := p.PathForRun(run)
	if err != nil {
		t.Fatal(err)
	}
	return domain.Resource{ID: "workspace:" + string(run), OwnerRunID: run, WorkspaceID: domain.WorkspaceID("run:" + string(run)), EffectID: domain.EffectID("prepare-workspace:" + string(run)), Kind: "worktree", Ownership: "exclusive", CleanupPhase: "post_run", State: "creating", Version: 2, Worktree: domain.WorktreeSpec{RepoPath: snap.Path, CommonDir: snap.CommonDir, Path: path, BaseOID: snap.OID, Branch: "refs/heads/codex/" + string(run), OwnerToken: rand.Text()}}
}
func TestWorktreeCreationRetainsOwnershipAndCommittedBase(t *testing.T) {
	p, g, repo := fixture(t)
	ctx := context.Background()
	r := resource(t, p, g, repo, "run-a")
	if err := os.WriteFile(filepath.Join(repo, "user-dirty.txt"), []byte("leave original alone"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err := p.Create(ctx, r)
	if err != nil || observed != r.Worktree {
		t.Fatalf("create: %+v %v", observed, err)
	}
	if _, err := os.Stat(filepath.Join(r.Worktree.Path, "user-dirty.txt")); !os.IsNotExist(err) {
		t.Fatal("copied uncommitted source checkout into worktree")
	}
	snap, err := p.Inspect(ctx, r)
	if err != nil || snap.Dirty || snap.Branch != r.Worktree.Branch || snap.OID != r.Worktree.BaseOID {
		t.Fatalf("wrong committed target: %+v %v", snap, err)
	}
	again, err := p.Create(ctx, r)
	if err != nil || again != observed {
		t.Fatalf("durable creation not recoverable: %+v %v", again, err)
	}
	forged := r
	forged.Worktree.OwnerToken = "different-owner"
	if _, err := p.Inspect(ctx, forged); err == nil {
		t.Fatal("path/name alone granted ownership")
	}
	trees, err := g.Worktrees(ctx, repo)
	if err != nil || len(trees) != 2 {
		t.Fatalf("duplicate worktree: %+v %v", trees, err)
	}
}
func TestExistingBranchIsNeverAdoptedAsOwnedCreation(t *testing.T) {
	p, g, repo := fixture(t)
	ctx := context.Background()
	r := resource(t, p, g, repo, "run-b")
	if err := g.CreateRef(ctx, "external-branch", repo, r.Worktree.Branch, r.Worktree.BaseOID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create(ctx, r); err == nil {
		t.Fatal("adopted foreign branch")
	}
	if _, err := p.Create(ctx, r); err == nil {
		t.Fatal("partial creation replayed")
	}
	if _, err := p.Inspect(ctx, r); err == nil {
		t.Fatal("unconfirmed partial creation became owned")
	}
	if _, err := os.Stat(r.Worktree.Path); !os.IsNotExist(err) {
		t.Fatalf("created on foreign branch: %v", err)
	}
}

func TestProjectInspectionPinsCanonicalRepositoryAndRejectsManagedRootOverlap(t *testing.T) {
	_, git, repo := fixture(t)
	ctx := context.Background()
	inspector := workspace.NewProjectInspector(git)
	request := domain.ProjectRegistration{ID: "p", RepoID: "r", RepoPath: repo, WorkspaceRoot: t.TempDir(), StableRef: "refs/heads/main"}
	project, err := inspector.InspectProject(ctx, request)
	if err != nil || project.CommonDir == "" || project.Owner != "" {
		t.Fatalf("repository observation: %+v %v", project, err)
	}
	request.WorkspaceRoot = repo
	if _, err := inspector.InspectProject(ctx, request); err == nil {
		t.Fatal("managed resources allowed inside source repository")
	}
	request.WorkspaceRoot = filepath.Dir(repo)
	if _, err := inspector.InspectProject(ctx, request); err == nil {
		t.Fatal("managed root may contain source repository")
	}
	request.WorkspaceRoot = t.TempDir()
	request.StableRef = "refs/heads/main~1"
	if _, err := inspector.InspectProject(ctx, request); err == nil {
		t.Fatal("revision expression registered as stable ref")
	}
}
