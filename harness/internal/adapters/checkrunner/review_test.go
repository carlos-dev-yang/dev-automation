//go:build darwin

package checkrunner_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/workspace"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type ownedFixture struct {
	processRoot string
	manager     *process.Manager
	source      *workspace.Provider
	store       *evidencefs.Store
	resource    domain.Resource
	repo        string
}

func newOwnedFixture(t *testing.T) ownedFixture {
	t.Helper()
	ctx := context.Background()
	processRoot := t.TempDir()
	manager, err := process.Open(processRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := manager.Close(); err != nil {
			t.Error(err)
		}
	})
	store, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	repo := t.TempDir()
	gitCommand(t, manager, repo, "init", "-b", "main")
	gitCommand(t, manager, repo, "config", "user.name", "Fixture")
	gitCommand(t, manager, repo, "config", "user.email", "fixture@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, manager, repo, "add", "source.txt")
	gitCommand(t, manager, repo, "-c", "commit.gpgsign=false", "commit", "-m", "initial")
	git, err := gitadapter.New("/usr/bin/git", manager)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := git.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := workspace.Open(t.TempDir(), git)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { provider.Close() })
	path, err := provider.PathForRun("run")
	if err != nil {
		t.Fatal(err)
	}
	resource := domain.Resource{ID: "workspace:run", OwnerRunID: "run", WorkspaceID: "run:run", Kind: "worktree", Ownership: "exclusive", CleanupPhase: "post_run", State: "creating", Worktree: domain.WorktreeSpec{RepoPath: snap.Path, CommonDir: snap.CommonDir, Path: path, BaseOID: snap.OID, Branch: "refs/heads/codex/run", OwnerToken: "owned-token"}}
	if _, err := provider.Create(ctx, resource); err != nil {
		t.Fatal(err)
	}
	resource.State = "present"
	return ownedFixture{processRoot: processRoot, manager: manager, source: provider, store: store, resource: resource, repo: repo}
}
func (f ownedFixture) request() domain.CheckExecution {
	return domain.CheckExecution{Resource: f.resource, OperationKey: "check:review", CWD: f.resource.Worktree.Path, Spec: domain.CheckSpec{ID: "test", Version: "1", Command: "fixture", TimeoutMillis: 30000, Required: true, DefinitionHash: "approved"}, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: f.resource.Worktree.BaseOID}}}
}
func gitCommand(t *testing.T, manager *process.Manager, cwd string, args ...string) {
	t.Helper()
	out, err := manager.Run(context.Background(), process.Spec{OperationKey: "git:" + time.Now().Format("150405.000000000"), Executable: "/usr/bin/git", CWD: cwd, Args: args, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 1 << 20})
	if err != nil || out.ExitCode != 0 {
		t.Fatalf("fixture git: %v %+v", err, out)
	}
}
func TestReviewIdenticalCommitInForeignCloneCannotSupplyCheckEvidence(t *testing.T) {
	f := newOwnedFixture(t)
	ctx := context.Background()
	clone := filepath.Join(t.TempDir(), "clone")
	gitCommand(t, f.manager, f.repo, "clone", "--no-hardlinks", f.repo, clone)
	managed := f.resource.Worktree.Path
	if err := os.Rename(managed, managed+"-preserved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(clone, managed); err != nil {
		t.Fatal(err)
	}
	runner, err := checkrunner.New(f.manager, f.source, f.store, map[string]checkrunner.Command{"fixture": {Executable: "/usr/bin/true"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := runner.Execute(ctx, f.request())
	if err == nil && result.Verdict == domain.Pass {
		t.Fatal("foreign clone laundered original candidate PASS")
	}
	if _, err := f.manager.Lookup(ctx, "check:review"); err == nil {
		t.Fatal("foreign workspace was executed")
	}
}

type spawnGap struct {
	failStop bool
	checkrunner.Process
	handle process.Handle
}

func (p *spawnGap) Start(ctx context.Context, s process.Spec) (process.StartResult, error) {
	r, err := p.Process.Start(ctx, s)
	if err != nil {
		return r, err
	}
	p.handle = r.Handle
	r.Outcome = "unknown"
	return r, errors.New("injected post-spawn persistence failure")
}
func TestReviewCheckSpawnFailureImmediatelyReclaimsKnownProcess(t *testing.T) {
	f := newOwnedFixture(t)
	ctx := context.Background()
	gap := &spawnGap{Process: f.manager}
	t.Cleanup(func() {
		if gap.handle.ID != "" {
			stop, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			f.manager.Stop(stop, gap.handle, 10*time.Millisecond)
		}
	})
	runner, err := checkrunner.New(gap, f.source, f.store, map[string]checkrunner.Command{"fixture": {Executable: "/bin/sleep"}})
	if err != nil {
		t.Fatal(err)
	}
	request := f.request()
	request.Spec.Args = []string{"30"}
	result, err := runner.Execute(ctx, request)
	if err != nil || result.Verdict != domain.Error {
		t.Fatalf("partial spawn not collected: %+v %v", result, err)
	}
	observed, err := f.manager.Observe(ctx, gap.handle)
	if err != nil || observed.State != "exited" {
		t.Fatalf("spawn error left process alive: %+v %v", observed, err)
	}
}

func (p *spawnGap) Stop(ctx context.Context, h process.Handle, grace time.Duration) (process.Observation, error) {
	if p.failStop {
		return process.Observation{State: "unknown"}, errors.New("injected stop failure")
	}
	return p.Process.Stop(ctx, h, grace)
}
func (p *spawnGap) Lookup(ctx context.Context, key string) (process.Handle, error) {
	h, err := p.Process.Lookup(ctx, key)
	if err != nil {
		return h, err
	}
	// Simulate the older disk marker missing the post-spawn PID/birth identity.
	h.PID = 0
	h.GroupID = 0
	h.StartIdentity = ""
	return h, nil
}
func TestReviewUnresolvedSpawnPreservesHandleForLaterRecovery(t *testing.T) {
	f := newOwnedFixture(t)
	ctx := context.Background()
	gap := &spawnGap{Process: f.manager, failStop: true}
	t.Cleanup(func() {
		if gap.handle.ID != "" {
			stop, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			f.manager.Stop(stop, gap.handle, 10*time.Millisecond)
		}
	})
	runner, err := checkrunner.New(gap, f.source, f.store, map[string]checkrunner.Command{"fixture": {Executable: "/bin/sleep"}})
	if err != nil {
		t.Fatal(err)
	}
	request := f.request()
	request.Spec.Args = []string{"30"}
	_, err = runner.Execute(ctx, request)
	var partial *process.ExecutionError
	if !errors.As(err, &partial) || partial.Handle.PID <= 0 {
		t.Fatalf("partial handle discarded: %v", err)
	}
	request.PartialHandle = partial.PartialExecutionHandle()
	gap.failStop = false
	result, err := runner.Recover(ctx, request)
	if err != nil || result.Verdict != domain.Error {
		t.Fatalf("durable hint did not recover old marker: %+v %v", result, err)
	}
	observed, err := f.manager.Observe(ctx, gap.handle)
	if err != nil || observed.State != "exited" {
		t.Fatalf("not quiescent: %+v %v", observed, err)
	}
}
