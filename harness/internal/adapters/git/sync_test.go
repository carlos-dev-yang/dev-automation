//go:build darwin

package git_test

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func syncFixture(t *testing.T) (*gitadapter.Client, string, string, *process.Manager, func(...string) string) {
	t.Helper()
	client, repo, manager := gitFixture(t)
	command := func(args ...string) string {
		t.Helper()
		out, err := manager.Run(context.Background(), process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
		if err != nil || !out.ExitKnown || out.ExitCode != 0 {
			t.Fatalf("fixture: %+v %v", out, err)
		}
		return strings.TrimSpace(string(out.Stdout))
	}
	remote := filepath.Join(t.TempDir(), "remote.git")
	command("init", "--bare", remote)
	return client, repo, remote, manager, command
}

func TestSyncPushesOnlyApprovedCommitAndRef(t *testing.T) {
	c, repo, remote, _, command := syncFixture(t)
	ctx := context.Background()
	ref := "refs/heads/codex/run-one"
	absent, err := c.ObserveRemoteRef(ctx, repo, remote, ref)
	if err != nil || absent.Exists || absent.OID != "" {
		t.Fatalf("new remote: %+v %v", absent, err)
	}
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "approved")
	approved := command("rev-parse", "HEAD")
	command("-c", "tag.gpgsign=false", "tag", "-a", "private-tag", "-m", "must not leak")
	command("config", "push.followTags", "true")
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "later unreviewed")
	later := command("rev-parse", "HEAD")
	got, err := c.PushCommit(ctx, "push-exact", repo, remote, ref, approved)
	if err != nil || !got.Exists || got.OID != approved || got.OID == later {
		t.Fatalf("exact candidate: %+v %v", got, err)
	}
	refs := command("--git-dir="+remote, "for-each-ref", "--format=%(refname) %(objectname)")
	if refs != ref+" "+approved {
		t.Fatalf("pushed unrelated refs: %s", refs)
	}
	got, err = c.PushCommit(ctx, "already-current", repo, remote, ref, approved)
	if err != nil || got.OID != approved {
		t.Fatalf("up to date: %+v %v", got, err)
	}
	got, err = c.PushCommit(ctx, "forward", repo, remote, ref, later)
	if err != nil || got.OID != later {
		t.Fatalf("normal forward: %+v %v", got, err)
	}
}

func TestSyncConflictAndLostReplyNeverResendOrForce(t *testing.T) {
	c, repo, remote, manager, command := syncFixture(t)
	ctx := context.Background()
	ref := "refs/heads/codex/run-one"
	base := command("rev-parse", "HEAD")
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "approved")
	approved := command("rev-parse", "HEAD")
	if _, err := c.PushCommit(ctx, "initial", repo, remote, ref, approved); err != nil {
		t.Fatal(err)
	}
	command("checkout", "--detach", base)
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "divergent")
	divergent := command("rev-parse", "HEAD")
	_, err := c.PushCommit(ctx, "divergent", repo, remote, ref, divergent)
	var notSent *domain.SyncNotSent
	if !errors.Is(err, domain.ErrConflict) || errors.As(err, &notSent) {
		t.Fatal("dispatch conflict misclassified", err)
	}
	got, err := c.ObserveRemoteRef(ctx, repo, remote, ref)
	if err != nil || got.OID != approved {
		t.Fatalf("remote overwritten: %+v %v", got, err)
	}
	command("checkout", "--detach", approved)
	command("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "new approved")
	next := command("rev-parse", "HEAD")
	loss := &syncReplyLoss{inner: manager}
	lostClient, err := gitadapter.New("/usr/bin/git", loss)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lostClient.PushCommit(ctx, "lost-reply", repo, remote, ref, next); err == nil || errors.As(err, &notSent) {
		t.Fatal("unknown reply claimed success/not sent", err)
	}
	for range 2 {
		got, err = lostClient.ObserveRemoteRef(ctx, repo, remote, ref)
		if err != nil || got.OID != next {
			t.Fatalf("read-only reconciliation: %+v %v", got, err)
		}
	}
	if loss.pushes != 1 {
		t.Fatal("read observation resent write", loss.pushes)
	}
}

type syncReplyLoss struct {
	inner  gitadapter.Runner
	pushes int
}

func (r *syncReplyLoss) Run(ctx context.Context, spec process.Spec) (process.Output, error) {
	out, err := r.inner.Run(ctx, spec)
	if slices.Contains(spec.Args, "push") {
		r.pushes++
		if err == nil && out.ExitKnown && out.ExitCode == 0 {
			return process.Output{}, errors.New("simulated reply loss after real remote write")
		}
	}
	return out, err
}

func TestSyncRejectsUnboundInputsBeforeDispatch(t *testing.T) {
	c, repo, remote, _, command := syncFixture(t)
	ctx := context.Background()
	ref := "refs/heads/codex/run-one"
	oid := command("rev-parse", "HEAD")
	for _, tc := range []struct{ remote, ref, oid string }{
		{"origin", ref, oid}, {"https://user:secret@example.invalid/repo", ref, oid},
		{"ext::command", ref, oid}, {remote, "refs/tags/release", oid},
		{remote, ref, "HEAD"}, {remote, ref, "+" + oid},
		{remote, "refs/heads/x:refs/heads/main", oid},
	} {
		_, err := c.PushCommit(ctx, rand.Text(), repo, tc.remote, tc.ref, tc.oid)
		var notSent *domain.SyncNotSent
		if err == nil || !errors.As(err, &notSent) {
			t.Fatalf("invalid binding dispatched: %+v %v", tc, err)
		}
	}
	other := filepath.Join(t.TempDir(), "wrong.git")
	command("init", "--bare", other)
	command("config", "url."+other+".pushInsteadOf", remote)
	_, err := c.PushCommit(ctx, "redirect", repo, remote, ref, oid)
	var notSent *domain.SyncNotSent
	if err == nil || !errors.As(err, &notSent) {
		t.Fatal("configured endpoint rewrite accepted", err)
	}
	for _, path := range []string{remote, other} {
		if refs := command("--git-dir="+path, "for-each-ref"); refs != "" {
			t.Fatal("preflight wrote remote", refs)
		}
	}
}

func TestSyncRejectsConfiguredRemoteNamedAsEndpoint(t *testing.T) {
	c, repo, remote, _, command := syncFixture(t)
	other := filepath.Join(t.TempDir(), "redirect.git")
	command("init", "--bare", other)
	command("config", "remote."+remote+".url", other)
	command("config", "remote."+remote+".pushurl", other)
	oid := command("rev-parse", "HEAD")
	_, err := c.PushCommit(context.Background(), "named-endpoint", repo, remote, "refs/heads/codex/run", oid)
	var notSent *domain.SyncNotSent
	if err == nil || !errors.As(err, &notSent) {
		t.Fatal("endpoint interpreted as configured remote", err)
	}
	if _, err := c.ObserveRemoteRef(context.Background(), repo, remote, "refs/heads/codex/run"); err == nil {
		t.Fatal("observation accepted redirected endpoint")
	}
	if refs := command("--git-dir="+other, "for-each-ref"); refs != "" {
		t.Fatal("registered endpoint redirected to another repository", refs)
	}
}

func TestSyncReconciliationRetiresOwnedCommandBeforeAcceptingRemoteTip(t *testing.T) {
	c, repo, remote, manager, command := syncFixture(t)
	ctx := context.Background()
	oid := command("rev-parse", "HEAD")
	ref := "refs/heads/codex/run-one"
	if _, err := c.PushCommit(ctx, "initial-remote", repo, remote, ref, oid); err != nil {
		t.Fatal(err)
	}
	snapshot, err := c.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	record := domain.SyncRecord{RunID: "run-one", EffectID: "git_sync:run-one", Actor: "owner", TargetRef: ref,
		Command: domain.SyncCommand{CommandID: "one", RemoteID: "origin", ExpectedRunVersion: 1, CandidateOID: oid, Reason: "approve"},
		Project: domain.Project{ID: "p", RepoPath: snapshot.Path, CommonDir: snapshot.CommonDir, Owner: "owner", StableRef: "refs/heads/main"},
		Remote:  domain.SyncRemote{Owner: "owner", PolicyVersion: "sync-v1", Registration: domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: remote, StableRef: "refs/heads/main"}}}
	// The original remote write is visible while the same owned operation still
	// has a live local client. A remote read alone cannot prove local retirement.
	started, err := manager.Start(ctx, process.Spec{OperationKey: string(record.EffectID), Executable: "/bin/sleep", Args: []string{"10"}, CWD: repo, Timeout: 10 * time.Second, MaxOutputBytes: 1024})
	if err != nil || started.Outcome != "started" {
		t.Fatal(started, err)
	}
	defer manager.Stop(ctx, started.Handle, 10*time.Millisecond)
	blocked := &unsettledSyncRunner{Runner: process.NewCommandRunner(manager)}
	blockedClient, err := gitadapter.New("/usr/bin/git", blocked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blockedClient.ObserveSync(ctx, record); !errors.Is(err, domain.ErrEvidenceUnavailable) || blocked.remoteReads != 0 {
		t.Fatal("unsettled local execution still accepted remote proof", err, blocked.remoteReads)
	}
	recovering, err := gitadapter.New("/usr/bin/git", process.NewCommandRunner(manager))
	if err != nil {
		t.Fatal(err)
	}
	observed, err := recovering.ObserveSync(ctx, record)
	if err != nil || !observed.Exists || observed.OID != oid {
		t.Fatal(observed, err)
	}
	if err := manager.ObserveOperationAbsent(ctx, string(record.EffectID)); err != nil {
		t.Fatal("remote match accepted with live/unretired local command", err)
	}
	if _, err := recovering.ObserveSync(ctx, record); err != nil {
		t.Fatal("retired command reconciliation not idempotent", err)
	}
}

type unsettledSyncRunner struct {
	gitadapter.Runner
	remoteReads int
}

func (r *unsettledSyncRunner) Run(ctx context.Context, spec process.Spec) (process.Output, error) {
	if slices.Contains(spec.Args, "ls-remote") {
		r.remoteReads++
	}
	return r.Runner.Run(ctx, spec)
}
func (*unsettledSyncRunner) ReconcileCommand(context.Context, string) error {
	return domain.ErrEvidenceUnavailable
}

func TestSyncRetryUsesDistinctBoundOperationForSameReviewedCandidate(t *testing.T) {
	_, repo, remote, manager, command := syncFixture(t)
	client, err := gitadapter.New("/usr/bin/git", process.NewCommandRunner(manager))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := client.Snapshot(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	oid := command("rev-parse", "HEAD")
	record := domain.SyncRecord{RunID: "run-one", EffectID: "git_sync:run-one:retry:approved-second", Actor: "owner", TargetRef: "refs/heads/codex/run-one", Command: domain.SyncCommand{CommandID: "second", RemoteID: "origin", ExpectedRunVersion: 1, CandidateOID: oid, Reason: "explicit retry"}, Project: domain.Project{ID: "p", RepoPath: snapshot.Path, CommonDir: snapshot.CommonDir, Owner: "owner", StableRef: "refs/heads/main"}, Remote: domain.SyncRemote{Owner: "owner", PolicyVersion: "sync-v1", Registration: domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: remote, StableRef: "refs/heads/main"}}}
	got, err := client.SyncCommit(t.Context(), record)
	if err != nil || !got.Exists || got.OID != oid {
		t.Fatal("approved retry rejected", got, err)
	}
	record.EffectID = "git_sync:another-run:retry:wrong"
	if _, err := client.SyncCommit(t.Context(), record); err == nil {
		t.Fatal("foreign operation accepted")
	}
}
