//go:build darwin

package git_test

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"testing"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestLocalIntegrationUsesExactCandidateAndExpectedBase(t *testing.T) {
	_, repo, manager := gitFixture(t)
	client, err := gitadapter.New("/usr/bin/git", process.NewCommandRunner(manager))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	command := func(args ...string) {
		t.Helper()
		out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
		if err != nil || !out.ExitKnown || out.ExitCode != 0 {
			t.Fatalf("fixture: %+v %v", out, err)
		}
	}
	base, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	command("checkout", "-b", "codex/work")
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "candidate")
	candidate, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "unreviewed later work")
	current, err := client.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := client.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	intent := domain.LocalIntegration{RunID: "run-test", EffectID: "local_integrate:run-test", Actor: "owner", PolicyVersion: "local-ff-v1", Project: domain.Project{Owner: "owner", RepoPath: snapshot.Path, CommonDir: snapshot.CommonDir, StableRef: "refs/heads/main"}, Command: domain.LocalIntegrationCommand{CommandID: "one", ExpectedRunVersion: 1, StableRef: "refs/heads/main", ExpectedStableOID: base, CandidateOID: candidate, Reason: "approved candidate"}}
	foreign := intent
	foreign.Project.CommonDir = filepath.Join(t.TempDir(), "foreign.git")
	if _, err := client.IntegrateLocal(ctx, foreign); err != nil {
		var rejected *domain.LocalIntegrationNotSent
		if !errors.Is(err, domain.ErrConflict) || !errors.As(err, &rejected) {
			t.Fatal("preflight result unknown", err)
		}
	} else {
		t.Fatal("repository identity changed")
	}
	applied, err := client.IntegrateLocal(ctx, intent)
	if err != nil || applied != candidate {
		t.Fatal(applied, err)
	}
	observed, err := client.ObserveLocalIntegration(ctx, intent)
	if err != nil || observed != candidate {
		t.Fatal(observed, err)
	}
	got, err := client.ResolveCommit(ctx, repo, "refs/heads/main")
	if err != nil || got != candidate || got == current {
		t.Fatal("integrated current HEAD instead of candidate", got, err)
	}
	if err := client.FastForwardRef(ctx, "stale-base", repo, "refs/heads/main", base, current); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale base advanced", err)
	}
	if err := client.FastForwardRef(ctx, "rollback", repo, "refs/heads/main", candidate, base); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("non fast-forward accepted", err)
	}
	if err := client.FastForwardRef(ctx, "expression", repo, "refs/heads/main", candidate, "HEAD"); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("dynamic target accepted", err)
	}
	stableView := filepath.Join(t.TempDir(), "user-stable")
	if err := client.AddWorktree(ctx, "user-checkout", repo, stableView, "refs/heads/main", false); err != nil {
		t.Fatal(err)
	}
	if err := client.FastForwardRef(ctx, "checked-out", repo, "refs/heads/main", candidate, current); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("user checkout moved", err)
	}
	got, err = client.ResolveCommit(ctx, repo, "refs/heads/main")
	if err != nil || got != candidate {
		t.Fatal("rejected effect changed ref", got, err)
	}
	command("symbolic-ref", "refs/heads/alias", "refs/heads/main")
	if err := client.FastForwardRef(ctx, "alias", repo, "refs/heads/alias", candidate, current); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("symbolic alias accepted", err)
	}
}

func TestLocalIntegrationObservationRetiresBeforeRepositoryRevalidation(t *testing.T) {
	_, repo, manager := gitFixture(t)
	client, err := gitadapter.New("/usr/bin/git", process.NewCommandRunner(manager))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	snapshot, err := client.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	record := domain.LocalIntegration{RunID: "run-test", EffectID: "local_integrate:run-test", Actor: "owner", PolicyVersion: "local-ff-v1",
		Project: domain.Project{Owner: "owner", RepoPath: snapshot.Path, CommonDir: snapshot.CommonDir, StableRef: "refs/heads/main"},
		Command: domain.LocalIntegrationCommand{CommandID: "one", ExpectedRunVersion: 1, StableRef: "refs/heads/main", ExpectedStableOID: snapshot.OID, CandidateOID: snapshot.OID, Reason: "approve"}}
	started, err := manager.Start(ctx, process.Spec{OperationKey: string(record.EffectID), Executable: "/bin/sleep", Args: []string{"10"}, CWD: repo, Timeout: 10 * time.Second, MaxOutputBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Stop(ctx, started.Handle, 10*time.Millisecond)
	record.Project.CommonDir = filepath.Join(t.TempDir(), "changed-common")
	if _, err := client.ObserveLocalIntegration(ctx, record); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("changed repository accepted", err)
	}
	if err := manager.ObserveOperationAbsent(ctx, string(record.EffectID)); err != nil {
		t.Fatal("repository failure skipped owned operation retirement", err)
	}
	record.Project.CommonDir = snapshot.CommonDir
	if oid, err := client.ObserveLocalIntegration(ctx, record); err != nil || oid != snapshot.OID {
		t.Fatal("restored repository not observed", oid, err)
	}
}
