//go:build darwin

package app

import (
	"context"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestDaemonRetainsCaseSourcesAfterWorktreeCleanup(t *testing.T) {
	runAutomaticScenario(t, "quick-document", false, true, false, "", func(ctx context.Context, runtime *daemonRuntime, client *protocol.Client, result kernel.ValidatedResult) {
		attempts, err := runtime.store.Attempts(ctx, result.RunID)
		if err != nil {
			t.Fatal(err)
		}
		var work domain.Attempt
		for _, a := range attempts {
			if a.BatchID == "" && a.Purpose == "work" {
				work = a
				break
			}
		}
		if work.ID == "" || !work.CleanupComplete {
			t.Fatal("source execution not retired", work)
		}
		body := domain.FeedbackBody{RunID: result.RunID, Category: "result", Summary: "build a regression case for this result", Details: "owner requests investigation, not a failure assertion", ClaimedEvidenceRefs: []string{}}
		raw, err := domain.EncodeStrict(body)
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Invoke(ctx, "report", api.Request{SchemaVersion: "v2", ProjectID: "project", CommandID: "case-source", Payload: raw})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var feedback domain.FeedbackRecord
		decodeResult(t, response, &feedback)
		response, err = client.Admin(ctx, "triage-feedback", api.AdminRequest{SchemaVersion: "v2", Evolution: &api.EvolutionRequest{ID: feedback.ID}})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var finding domain.EvolutionFinding
		decodeResult(t, response, &finding)
		command := domain.CaseCommand{CommandID: "clean-case", Finding: domain.FindingVersion{ID: finding.ID, Version: finding.Version}, AttemptID: work.ID, Name: "document edit acceptance", Input: "Update a synthetic documentation file with the required text.", RedactionNote: "original prompt and paths replaced by synthetic description", Expected: []domain.CaseExpectation{{ID: "complete", Verdict: domain.Pass, Description: "committed document satisfies the accepted requirements"}}, Environment: "temporary local fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}}
		response, err = client.Admin(ctx, "create-case", api.AdminRequest{SchemaVersion: "v2", Evolution: &api.EvolutionRequest{ProjectID: "project", Case: &command}})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var c domain.EvolutionCase
		decodeResult(t, response, &c)
		source := c.Source
		if len(source.Missing) != 0 || source.AttemptID != work.ID || source.Manifest == nil || source.Manifest.Requested.Model == "" || !source.Manifest.Template.Valid() || !source.Manifest.Bundle.Valid() || source.Contract != source.Manifest.Contract || !source.RunInitialBase.Known || source.BaseKind != "run_initial_base" {
			t.Fatal("historical replay source lost or inferred", source)
		}
		if source.Manifest.Binding.RunID != result.RunID || source.Manifest.Binding.PlanRevision != work.PlanRevision {
			t.Fatal("borrowed source binding", source)
		}
		resources, err := runtime.store.Resources(ctx, result.RunID)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range resources {
			if r.Kind == "worktree" && r.State != "removed" {
				t.Fatal("case required a retained live worktree", r)
			}
		}
		after, err := runtime.store.Attempts(ctx, result.RunID)
		if err != nil || len(after) != len(attempts) {
			t.Fatal("case started a replay", after, err)
		}
	})
}
