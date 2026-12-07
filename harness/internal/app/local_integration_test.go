//go:build darwin

package app

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestDaemonIntegratesOnlyExplicitValidatedCandidate(t *testing.T) {
	runAutomaticHTTPMode(t, "quick-document", false, true)
}
func assertLocalIntegrationHTTP(t *testing.T, ctx context.Context, runtime *daemonRuntime, client *protocol.Client, repo string, result kernel.ValidatedResult) {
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
	// Explicitly detach the temporary fixture's user checkout. Production must
	// never move a branch behind a user's checked-out working tree.
	git("checkout", "--detach")
	run, err := runtime.store.ReadRun(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	command := domain.LocalIntegrationCommand{CommandID: "integrate-local", ExpectedRunVersion: run.Version, StableRef: "refs/heads/stable", ExpectedStableOID: base, CandidateOID: result.Candidate.Target.Commit.OID, Reason: "approve exact local candidate"}
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, LocalIntegration: &command}
	response, err := client.Control(ctx, "integrate_local", req)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	for {
		response, err = client.Control(ctx, "integration_status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var integration domain.LocalIntegration
		decodeResult(t, response, &integration)
		if integration.Status == "succeeded" {
			if integration.ResultingOID != command.CandidateOID || integration.BatchID != result.Verification.ID || integration.Project.StableRef != "refs/heads/stable" {
				t.Fatal(integration)
			}
			break
		}
		if integration.Status == "unknown" {
			t.Fatal("local integration unexpectedly unknown", integration)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	cleanupDeadline := time.Now().Add(10 * time.Second)
	for {
		final, err := runtime.store.ReadFinalization(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if final.Status == "complete" {
			break
		}
		if time.Now().After(cleanupDeadline) {
			t.Fatal("integrated Run still has owned leftovers", final)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	resources, err := runtime.store.Resources(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, resource := range resources {
		if resource.State != "removed" {
			t.Fatal("owned resource remains", resource)
		}
	}
	if refs := git("for-each-ref", "--format=%(refname)", "refs/heads/codex/"+string(run.ID)); refs != "" {
		t.Fatal("local Run branch remains", refs)
	}
	if got := git("rev-parse", "refs/heads/stable"); got != command.CandidateOID {
		t.Fatal("stable did not receive verified candidate", got)
	}
	if got := git("rev-parse", "HEAD"); got != base {
		t.Fatal("user checkout changed", got)
	}
	repeated, err := client.Control(ctx, "integrate_local", req)
	if err != nil || repeated.Error != nil {
		t.Fatal(repeated, err)
	}
	events, err := runtime.store.Events(ctx, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, event := range events {
		if event.Kind == "integration.local_requested" {
			count++
		}
	}
	current, _ := runtime.store.ReadRun(ctx, run.ID)
	if count != 1 || current.Version != run.Version || current.Request.Goal != domain.GoalValidated {
		t.Fatal("replay changed original Run", count, current)
	}
}
