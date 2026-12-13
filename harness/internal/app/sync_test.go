//go:build darwin

package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestDaemonSyncsOnlyExplicitValidatedCandidate(t *testing.T) {
	runAutomaticScenario(t, "quick-document", false, false, false, "push")
}
func TestDaemonReobservesSyncOnlyOnExplicitReadPermit(t *testing.T) {
	runAutomaticScenario(t, "quick-document", false, false, false, "reconcile")
}
func assertRemoteSyncHTTP(t *testing.T, ctx context.Context, runtime *daemonRuntime, client *protocol.Client, repo string, result kernel.ValidatedResult, reconcile bool) {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "/usr/bin/git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(string(out), err)
		}
		return strings.TrimSpace(string(out))
	}
	base := git("rev-parse", "refs/heads/stable")
	remote := filepath.Join(t.TempDir(), "remote.git")
	git("init", "--bare", remote)
	registration := domain.SyncRemoteRegistration{ID: "origin", ProjectID: "project", Endpoint: remote, StableRef: "refs/heads/main"}
	registered, err := client.Admin(ctx, "register-sync-remote", api.AdminRequest{SchemaVersion: "v2", SyncRemote: &registration})
	if err != nil || registered.Error != nil {
		t.Fatal(registered, err)
	}
	run, err := runtime.store.ReadRun(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	ref := "refs/heads/codex/" + string(run.ID)
	oid := result.Candidate.Target.Commit.OID
	// Simulate unrelated later work after the verified Run has retired its worktree.
	later := git("-c", "commit.gpgsign=false", "commit-tree", oid+"^{tree}", "-p", oid, "-m", "unreviewed later commit")
	git("update-ref", ref, later, oid)
	if reconcile {
		// The approved ancestor cannot replace this newer remote ref via ordinary push.
		git("push", remote, later+":"+ref)
	}
	command := domain.SyncCommand{CommandID: "push-approved", ExpectedRunVersion: run.Version, RemoteID: "origin", CandidateOID: oid, Reason: "approve work branch push"}
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Sync: &command}
	response, err := client.Control(ctx, "sync", req)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	if reconcile {
		assertExplicitSyncRecovery(t, ctx, client, run, remote, ref, later, oid, git)
	}
	for {
		response, err = client.Control(ctx, "sync_status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var record domain.SyncRecord
		decodeResult(t, response, &record)
		if record.Status == "succeeded" {
			if !record.Observation.Exists || record.Observation.OID != oid || record.TargetRef != ref || record.BatchID != result.Verification.ID || record.ObservedAt == 0 {
				t.Fatal("wrong sync binding", record)
			}
			break
		}
		if record.Status != "pending" && record.Status != "executing" {
			t.Fatal("sync did not complete", record)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if got := git("--git-dir="+remote, "for-each-ref", "--format=%(refname) %(objectname)"); got != ref+" "+oid {
		t.Fatal("wrong remote refs", got)
	}
	if git("rev-parse", "HEAD") != base || git("rev-parse", "refs/heads/stable") != base || git("rev-parse", ref) != later {
		t.Fatal("sync rewrote local branch or stable checkout")
	}
	response, err = client.Control(ctx, "sync", req)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	events, err := runtime.store.Events(ctx, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	requested, sent, completed := 0, 0, 0
	for _, event := range events {
		switch event.Kind {
		case "sync.requested":
			requested++
		case "sync.executing":
			sent++
		case "sync.succeeded":
			completed++
		}
	}
	current, _ := runtime.store.ReadRun(ctx, run.ID)
	if requested != 1 || sent != 1 || completed != 1 || current.Version != run.Version || current.Status != domain.RunDone || current.Request.Goal != domain.GoalValidated {
		t.Fatal("replay duplicated action or rewrote goal", current, requested, sent, completed)
	}
}

// Fixture changes only the disposable bare remote. Production recovery may read
// that changed fact, but must never resend its original push.
func assertExplicitSyncRecovery(t *testing.T, ctx context.Context, client *protocol.Client, run domain.Run, remote, ref, later, oid string, git func(...string) string) {
	t.Helper()
	await := func(status, consumed string) domain.SyncRecord {
		t.Helper()
		var last domain.SyncRecord
		for {
			response, err := client.Control(ctx, "sync_status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID})
			if err != nil || response.Error != nil {
				t.Fatalf("sync_status run=%s awaiting=%s permit=%q last=%s consumed=%q context=%v response=%v err=%v", run.ID, status, consumed, last.Status, last.ObservationConsumedID, ctx.Err(), response.Error, err)
			}
			var r domain.SyncRecord
			decodeResult(t, response, &r)
			last = r
			if r.Status == status && r.ObservationConsumedID == consumed {
				return r
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err(), r)
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	await("unknown", "")
	cmd := domain.ReobserveCommand{CommandID: "observe-later", ExpectedRunVersion: run.Version, Reason: "inspect remote conflict"}
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Reobserve: &cmd}
	response, err := client.Control(ctx, "observe_sync", req)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	r := await("unknown", cmd.CommandID)
	// The consumed permit is persisted before I/O; wait for its observed tip.
	for r.Observation.OID != later {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err(), r)
		case <-time.After(10 * time.Millisecond):
		}
		r = await("unknown", cmd.CommandID)
	}
	git("--git-dir="+remote, "update-ref", ref, oid, later)
	cmd.CommandID = "observe-corrected"
	response, err = client.Control(ctx, "observe_sync", req)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	await("succeeded", cmd.CommandID)
}

func TestDaemonCompletesInitialSyncedGoalThroughApproval(t *testing.T) {
	runAutomaticScenario(t, "quick-document", false, false, false, "goal")
}

func TestDaemonDevelopmentCompletesInitialSyncedGoal(t *testing.T) {
	runAutomaticScenario(t, "dev-feature", false, false, false, "goal")
}

func approveInitialSync(t *testing.T, ctx context.Context, runtime *daemonRuntime, client *protocol.Client, repo string, run domain.Run) {
	t.Helper()
	if run.Request.Goal != domain.GoalSynced {
		t.Fatal(run)
	}
	if _, err := runtime.store.ReadFinalization(ctx, run.ID); err == nil {
		t.Fatal("sync wait started cleanup")
	}
	response, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "result", RunID: run.ID}})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	var result kernel.ValidatedResult
	decodeResult(t, response, &result)
	remote := filepath.Join(t.TempDir(), "synced.git")
	cmd := exec.CommandContext(ctx, "/usr/bin/git", "init", "--bare", remote)
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	registration := domain.SyncRemoteRegistration{ID: "initial", ProjectID: "project", Endpoint: remote, StableRef: "refs/heads/main"}
	registered, err := client.Admin(ctx, "register-sync-remote", api.AdminRequest{SchemaVersion: "v2", SyncRemote: &registration})
	if err != nil || registered.Error != nil {
		t.Fatal(registered, err)
	}
	before, err := runtime.store.Attempts(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	command := domain.SyncCommand{CommandID: "initial-push", ExpectedRunVersion: run.Version, RemoteID: "initial", CandidateOID: result.Candidate.Target.Commit.OID, Reason: "approve initial remote goal"}
	response, err = client.Control(ctx, "sync", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Sync: &command})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	for {
		current, err := runtime.store.ReadRun(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.Status == domain.RunDone {
			if current.Request.Goal != domain.GoalSynced || current.InputHash != run.InputHash {
				t.Fatal(current)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err(), current)
		case <-time.After(10 * time.Millisecond):
		}
	}
	cmd = exec.CommandContext(ctx, "/usr/bin/git", "--git-dir="+remote, "for-each-ref", "--format=%(refname) %(objectname)")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "refs/heads/codex/"+string(run.ID)+" "+command.CandidateOID {
		t.Fatal(string(out), err)
	}
	attempts, err := runtime.store.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != len(before) {
		t.Fatal("sync issued another worker", attempts, err)
	}
}
