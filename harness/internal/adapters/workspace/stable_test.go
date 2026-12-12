//go:build darwin

package workspace_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestStableViewPinsSourceAndReusesOneDetachedSpace(t *testing.T) {
	provider, git, repo := fixture(t)
	ctx := context.Background()
	snap, err := git.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	path, err := provider.PathForStableView("project")
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.StableViewSpec{ProjectID: "project", RepoID: "repo", RepoPath: snap.Path, CommonDir: snap.CommonDir, Path: path, StableRef: "refs/heads/main", OID: snap.OID, OwnerToken: "owned-view"}
	first := domain.StableViewRequest{Spec: spec, Generation: 1, OperationKey: "prepare-view:first"}
	if _, err := provider.PrepareView(ctx, first); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.PrepareView(ctx, first); err != nil {
		t.Fatal("duplicate prepare", err)
	}
	runner, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	out, err := runner.Run(ctx, process.Spec{OperationKey: "advance-main", Executable: "/usr/bin/git", Args: []string{"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "next"}, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: time.Second, MaxOutputBytes: 65536})
	if err != nil || out.ExitCode != 0 {
		t.Fatalf("fixture commit: %+v %v", out, err)
	}
	current, err := git.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if current.OID == spec.OID {
		t.Fatal("fixture did not advance stable")
	}
	pinned, err := provider.InspectView(ctx, spec, 1)
	if err != nil || pinned.OID != spec.OID || pinned.Branch != "" {
		t.Fatalf("live stable moved reader: %+v %v", pinned, err)
	}
	next := first
	next.PreviousOID = spec.OID
	next.Spec.OID = current.OID
	next.Generation = 2
	next.OperationKey = "prepare-view:second"
	foreign := next
	foreign.Spec.OwnerToken = "foreign"
	if _, err := provider.PrepareView(ctx, foreign); err == nil {
		t.Fatal("adopted foreign view")
	}
	if err := os.WriteFile(filepath.Join(path, "uncommitted"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.PrepareView(ctx, next); !errors.Is(err, domain.ErrPreparationNotStarted) {
		t.Fatal("dirty preflight was not distinguished from unknown", err)
	}
	if data, err := os.ReadFile(filepath.Join(path, "uncommitted")); err != nil || string(data) != "keep" {
		t.Fatal("dirty work lost")
	}
	if err := provider.ObserveViewUnstarted(ctx, next); err == nil {
		t.Fatal("dirty prior view released")
	}
	if err := os.Remove(filepath.Join(path, "uncommitted")); err != nil {
		t.Fatal(err)
	}
	if err := provider.ObserveViewUnstarted(ctx, next); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.PrepareView(ctx, next); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(info, after) {
		t.Fatal("created per-request worktree", err)
	}
	if _, err := provider.InspectView(ctx, spec, 1); err == nil {
		t.Fatal("old reader accepted refreshed generation")
	}
	if _, err := provider.ObserveViewPrepared(ctx, next); err != nil {
		t.Fatal(err)
	}
	trees, err := git.Worktrees(ctx, repo)
	if err != nil || len(trees) != 2 {
		t.Fatalf("view count: %+v %v", trees, err)
	}
	if err := git.RemoveWorktree(ctx, "retire-view", repo, path); err != nil {
		t.Fatal(err)
	}
	next.PreviousOID = current.OID
	next.Generation++
	next.OperationKey = "prepare-view:missing"
	if _, err := provider.PrepareView(ctx, next); err != nil {
		t.Fatal("owned missing view", err)
	}
	if got, err := provider.InspectView(ctx, next.Spec, next.Generation); err != nil || got.OID != current.OID {
		t.Fatal(got, err)
	}
}

func TestUnstartedViewCancellationDoesNotRequireExecutableTarget(t *testing.T) {
	provider, git, repo := fixture(t)
	ctx := context.Background()
	snap, err := git.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	path, err := provider.PathForStableView("project")
	if err != nil {
		t.Fatal(err)
	}
	// A once-resolved tracking reference may disappear before the first prepare.
	request := domain.StableViewRequest{Spec: domain.StableViewSpec{ProjectID: "project", RepoID: "repo", RepoPath: snap.Path, CommonDir: snap.CommonDir, Path: path, StableRef: "refs/remotes/origin/removed", OID: snap.OID, OwnerToken: "owner"}, Generation: 1, OperationKey: "cancel-unstarted"}
	if _, err := provider.PrepareView(ctx, request); !errors.Is(err, domain.ErrPreparationNotStarted) {
		t.Fatal("preflight must be unstarted", err)
	}
	if err := provider.ObserveViewUnstarted(ctx, request); err != nil {
		t.Fatal("cancellation requires obsolete target", err)
	}
	foreign := request
	foreign.Spec.CommonDir = filepath.Join(repo, "other")
	if err := provider.ObserveViewUnstarted(ctx, foreign); err == nil {
		t.Fatal("foreign repository accepted")
	}
}
