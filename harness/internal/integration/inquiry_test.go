package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestInquiryCompletesFromMatchingAnswerArtifactWithoutEvaluatorFanout(t *testing.T) {
	for _, scenario := range []string{"answer", "body_substitution", "wrong_workflow", "restart_valid", "restart_missing", "restart_foreign"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			restart := scenario == "restart_valid" || scenario == "restart_missing" || scenario == "restart_foreign"
			store, err := sqlite.Open(ctx, filepath.Join(root, "state.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			fs, err := evidencefs.Open(filepath.Join(root, "artifacts"))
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
			plan := domain.Plan{Workflow: name, Version: "v2.4", ContractHash: "contract", InputRef: "fixture-input", BudgetCalls: 2, Steps: []domain.StepSpec{{Name: "answer", ManagedProof: restart, Kind: domain.StepWork, Role: "reader", TimeoutMillis: 1000, Requirements: []string{"answer"}}}}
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
			if restart {
				submit := string(worker.ID)
				if scenario == "restart_foreign" {
					submit = "prior"
				}
				err = store.Transact(ctx, func(tx ports.StateTx) error {
					for kind, id := range map[string]string{"mcp.guide": string(worker.ID), "mcp.submit": submit} {
						if e := tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: kind, EntityID: id, Payload: "{}", CreatedAt: 1}); e != nil {
							return e
						}
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "restart_missing" {
					if err := os.Remove(filepath.Join(root, "artifacts", "objects", body.Hash)); err != nil {
						t.Fatal(err)
					}
				}
				cmd := exec.Command(os.Args[0], "-test.run=^TestReopenedInquiryConsumer$")
				cmd.Env = append(os.Environ(), "TEST_INQUIRY_ROOT="+root, "TEST_INQUIRY_RUN="+string(run.ID), "TEST_INQUIRY_STEP="+string(ids[0]), "TEST_INQUIRY_MODE="+scenario)
				if out, e := cmd.CombinedOutput(); e != nil {
					t.Fatalf("%v %s", e, out)
				}
				return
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

// A separate process opens only persisted artifacts and SQLite state.
func TestReopenedInquiryConsumer(t *testing.T) {
	root := os.Getenv("TEST_INQUIRY_ROOT")
	if root == "" {
		t.Skip("subprocess of inquiry recovery test")
	}
	ctx := t.Context()
	store, err := sqlite.Open(ctx, filepath.Join(root, "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fs, err := evidencefs.Open(filepath.Join(root, "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	id := domain.StepID(os.Getenv("TEST_INQUIRY_STEP"))
	rid := domain.RunID(os.Getenv("TEST_INQUIRY_RUN"))
	err = svc.AcceptInquiry(ctx, id)
	mode := os.Getenv("TEST_INQUIRY_MODE")
	if mode == "restart_missing" {
		if !errors.Is(err, domain.ErrEvidenceUnavailable) {
			t.Fatal("missing output", err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	done, finish := svc.FinishRun(ctx, rid)
	if mode == "restart_valid" {
		if finish != nil || done.Status != domain.RunDone {
			t.Fatal(finish, done.Status)
		}
		return
	}
	r, err := store.ReadRun(ctx, rid)
	if err != nil || finish == nil || r.Status.Terminal() {
		t.Fatal(err, finish, r.Status)
	}
	if mode == "restart_foreign" && r.WaitReason != "evidence_unavailable" {
		t.Fatal(r.WaitReason)
	}
	if _, err := store.ReadFinalization(ctx, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unexpected cleanup", err)
	}
}
