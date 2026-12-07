package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"path/filepath"
	"testing"
)

func TestInquiryCompletesFromMatchingAnswerArtifactWithoutEvaluatorFanout(t *testing.T) {
	for _, scenario := range []string{"answer", "body_substitution", "wrong_workflow"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			registerProject(t, store, "owner", "p", "r")
			svc := testService(store, kernel.WithEvidence(fs))
			run, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "cli", ExternalKey: "question", Text: "Explain this design", Goal: domain.GoalAnswer})
			if err != nil {
				t.Fatal(err)
			}
			name := "inquiry"
			if scenario == "wrong_workflow" {
				name = "quick-code"
			}
			plan := domain.Plan{Workflow: name, Version: "v2.4", ContractHash: "contract", InputRef: "fixture-input", BudgetCalls: 2, Steps: []domain.StepSpec{{Name: "answer", Kind: domain.StepWork, Role: "reader", TimeoutMillis: 1000, Requirements: []string{"answer"}}}}
			if _, err := svc.SetPlan(ctx, run.ID, "owner", run.Version, plan); err != nil {
				t.Fatal(err)
			}
			report := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "Answer ready", ProgressRef: "answer", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{"reference:design"}, Artifact: &domain.ArtifactDelivery{Format: "markdown", Content: "# Answer\nA stable Run ID connects each step."}}
			raw, err := domain.EncodeStrict(report)
			if err != nil {
				t.Fatal(err)
			}
			reportRef := evidence(t, fs, string(raw))
			ids, _ := store.FindActionCandidates(ctx, 10)
			worker := finishWorker(t, store, svc, ids[0], false, reportRef)
			content := report.Artifact.Content
			if scenario == "body_substitution" {
				content = "different answer"
			}
			body := evidence(t, fs, content)
			target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}
			if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Body: body, Manifest: evidence(t, fs, "manifest"), Report: reportRef}); err != nil {
				t.Fatal(err)
			}
			err = svc.AcceptInquiry(ctx, ids[0])
			if scenario != "answer" {
				if err == nil {
					t.Fatal("inquiry predicate bypassed")
				}
				if _, err := svc.FinishRun(ctx, run.ID); err == nil {
					t.Fatal("invalid answer completed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.AcceptInquiry(ctx, ids[0]); err != nil {
				t.Fatal(err)
			}
			done, err := svc.FinishRun(ctx, run.ID)
			if err != nil || done.ID != run.ID || done.Status != domain.RunDone {
				t.Fatalf("inquiry did not finish: %+v %v", done, err)
			}
			attempts, err := store.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 1 {
				t.Fatal("inquiry spawned extra evaluation attempts")
			}
			effects, err := store.PendingEffects(ctx, 10)
			if err != nil || len(effects) != 1 || effects[0].Kind != "post_run_finalize" {
				t.Fatalf("answer cleanup trigger: %+v %v", effects, err)
			}
		})
	}
}
