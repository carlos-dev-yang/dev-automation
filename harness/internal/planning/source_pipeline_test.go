//go:build darwin

package planning_test

import (
	"context"
	"crypto/rand"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/workspace"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func preparePinnedFixture(t *testing.T, ctx context.Context, state *sqlite.Store, svc *kernel.Service, run domain.Run) (*workspace.Provider, *domain.SourceBinding) {
	t.Helper()
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.Close() })
	repo := t.TempDir()
	command := func(args ...string) {
		t.Helper()
		out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
		if err != nil || !out.ExitKnown || out.ExitCode != 0 {
			t.Fatalf("fixture Git: %+v %v", out, err)
		}
	}
	command("init", "-b", "main")
	command("config", "user.name", "Fixture")
	command("config", "user.email", "fixture@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("pinned first revision"), 0600); err != nil {
		t.Fatal(err)
	}
	command("add", "source.txt")
	command("-c", "commit.gpgsign=false", "commit", "-m", "first")
	git, err := gitadapter.New("/usr/bin/git", manager)
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	provider, err := workspace.Open(root, git)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { provider.Close() })
	snap, err := git.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	project := domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: snap.Path, CommonDir: snap.CommonDir, WorkspaceRoot: root, StableRef: "refs/heads/main", CreatedAt: time.Now().UnixMilli()}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertProject(ctx, project) }); err != nil {
		t.Fatal(err)
	}
	spec := domain.StableViewSpec{ProjectID: "p", RepoID: "r", RepoPath: snap.Path, CommonDir: snap.CommonDir, Path: domain.StableViewPath(root, "p"), StableRef: project.StableRef, OID: snap.OID, OwnerToken: "stable-view-owner"}
	resource, err := svc.PrepareStableView(ctx, run.ID, "owner", spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewStableViewDriver(svc, provider).PrepareEffect(ctx, resource.EffectID); err != nil {
		t.Fatal(err)
	}
	pinned, err := svc.PreparedSource(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("newer branch content"), 0600); err != nil {
		t.Fatal(err)
	}
	command("add", "source.txt")
	command("-c", "commit.gpgsign=false", "commit", "-m", "next")
	return provider, &pinned
}
