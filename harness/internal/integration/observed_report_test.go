package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"os"
	"path/filepath"
	"testing"
)

type reportedExecutor struct {
	lifecycleExecutor
	transcript domain.ArtifactRef
}

func (e *reportedExecutor) Collect(ctx context.Context, id domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	r, err := e.lifecycleExecutor.Collect(ctx, id)
	r.Transcript = e.transcript
	return r, err
}
func TestCollectedWorkerQuestionPersistsBeforeSameRunResume(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "question", true: "missing_transcript"}[missing], func(t *testing.T) {
			store, _, run := plannedRun(t)
			ctx := context.Background()
			root := t.TempDir()
			fs, err := evidencefs.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(store, kernel.WithEvidence(fs))
			ids, _ := store.FindActionCandidates(ctx, 10)
			claim, err := svc.Claim(ctx, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			report := evidence(t, fs, `{"schema_version":"v2","intent":"needs_decision","summary":"Need API decision","progress_ref":"progress-1","checks":[],"risks":[],"evidence_refs":[],"decision":{"question":"Which API?","options":["A","B"],"recommendation":"A","impact":"Changes callers"}}`)
			transcript := evidence(t, fs, "stdout and stderr evidence")
			executor := &reportedExecutor{lifecycleExecutor: lifecycleExecutor{ref: report, observation: domain.Observation{State: "exited"}}, transcript: transcript}
			driver := kernel.NewExecutionDriver(svc, executor)
			seedOwnedResource(t, store, run)
			effects, _ := store.PendingEffects(ctx, 10)
			if err := driver.StartEffect(ctx, effects[0].ID); err != nil {
				t.Fatal(err)
			}
			if missing {
				if err := os.Remove(filepath.Join(root, "objects", transcript.Hash)); err != nil {
					t.Fatal(err)
				}
			}
			err = driver.ReconcileRun(ctx, run.ID, false)
			if missing {
				if err == nil {
					t.Fatal("missing logs permitted collection")
				}
				attempts, _ := store.Attempts(ctx, run.ID)
				if attempts[0].Status == domain.AttemptExited {
					t.Fatal("evidence loss finalized attempt")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			waiting, err := store.ReadRun(ctx, run.ID)
			if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "decision" {
				t.Fatalf("question became completion: %+v %v", waiting, err)
			}
			decision, err := store.PendingDecision(ctx, run.ID)
			if err != nil || decision.Details.Question != "Which API?" || decision.ProgressRef != "progress-1" {
				t.Fatalf("decision lost: %+v %v", decision, err)
			}
			attempts, _ := store.Attempts(ctx, run.ID)
			if attempts[0].TranscriptRef != transcript.ID || attempts[0].OutputRef != report.ID {
				t.Fatal("log/report association lost")
			}
			if err := svc.AnswerWithinScope(ctx, decision.ID, "owner", waiting.Version, "B"); err != nil {
				t.Fatal(err)
			}
			next, err := svc.Claim(ctx, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			if next.Attempt.RunID != run.ID || next.Attempt.ID == claim.Attempt.ID || next.Attempt.Purpose != "decision_resume" {
				t.Fatal("answer did not resume same run")
			}
		})
	}
}
