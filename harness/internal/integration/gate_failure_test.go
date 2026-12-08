package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestIndependentGateFailureWaitsWithoutWorkerOrAutomaticRetry(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "failed_check", true: "changed_source"}[changed], func(t *testing.T) {
			ctx := context.Background()
			check := domain.CheckSpec{ID: "verify", Version: "1", Command: "go", TimeoutMillis: 1000, Required: true, DefinitionHash: "approved"}
			specs := []domain.StepSpec{{Name: "slice", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}}, {Name: "checkpoint", Kind: domain.StepGate, Role: "gate", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}}}
			state, _, run := plannedRunWithSteps(t, specs)
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			service := testService(state, kernel.WithEvidence(fs))
			ref := evidence(t, fs, "fixed worker and verification evidence")
			ids, err := state.FindActionCandidates(ctx, 10)
			if err != nil || len(ids) != 1 {
				t.Fatal(ids, err)
			}
			producer := finishWorker(t, state, service, ids[0], false, ref)
			target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "candidate"}}
			if err := service.CaptureCandidate(ctx, producer.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
				t.Fatal(err)
			}
			var gate domain.EvaluationBatch
			for stage := 0; stage < 2; stage++ {
				if stage == 1 {
					if err := service.AdvancePlan(ctx, run.ID); err != nil {
						t.Fatal(err)
					}
					ids, err = state.FindActionCandidates(ctx, 10)
					if err != nil || len(ids) != 1 {
						t.Fatal(ids, err)
					}
				}
				batch, err := service.BeginVerification(ctx, ids[0])
				if err != nil {
					t.Fatal(err)
				}
				if stage == 1 {
					if err := service.WaitForVerificationDecision(ctx, ids[0]); !errors.Is(err, domain.ErrConflict) {
						t.Fatal("unfinished gate paused as final failure", err)
					}
				}
				if _, err := service.BeginCheck(ctx, batch.ID, check.ID); err != nil {
					t.Fatal(err)
				}
				verdict := domain.Pass
				if stage == 1 && !changed {
					verdict = domain.Fail
				}
				if err := service.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: check.ID, Target: target, DefinitionHash: check.DefinitionHash, Verdict: verdict, Output: ref, SourceChanged: stage == 1 && changed}); err != nil {
					t.Fatal(err)
				}
				if _, err := service.FinishVerification(ctx, batch.ID, target); err != nil {
					t.Fatal(err)
				}
				gate, err = state.ReadBatch(ctx, batch.ID)
				if err != nil {
					t.Fatal(err)
				}
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := service.WaitForVerificationDecision(ctx, gate.StepID); err != nil {
				t.Fatal("gate tried to read nonexistent worker", err)
			}
			waiting, err := state.ReadRun(ctx, run.ID)
			if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "decision" {
				t.Fatal(waiting, err)
			}
			service = testService(state, kernel.WithEvidence(fs))
			if err := service.WaitForVerificationDecision(ctx, gate.StepID); err != nil {
				t.Fatal("restart duplicated failure handling", err)
			}
			current, err := state.ReadRun(ctx, run.ID)
			if err != nil || !reflect.DeepEqual(current, waiting) {
				t.Fatal("wait retry changed run", current, err)
			}
			application := api.NewManaged(service, nil)
			status, err := application.Control(ctx, "status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID}, api.Principal{Actor: "owner"})
			if err != nil {
				t.Fatal(err)
			}
			view := status.(api.RunStatus)
			if view.Decision != nil || view.GateFailure == nil || view.GateFailure.BatchID != gate.ID || view.GateFailure.BatchVersion != gate.Version || !view.GateFailure.Candidate.Target.Equal(target) || view.GateFailure.Candidate.AttemptID != producer.ID || !reflect.DeepEqual(view.GateFailure.Result, gate.Result) || view.GateFailure.SourceChanged != changed {
				t.Fatal("failure lost scope/provenance or invented worker decision", view)
			}
			if _, err := application.Control(ctx, "answer", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Version: waiting.Version, DecisionID: gate.ID, Answer: "accept anyway"}, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("free-form answer overrode failed gate", err)
			}
			if _, err := service.BeginVerification(ctx, gate.StepID); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("failed gate retried without recovery", err)
			}
			if _, err := service.FinishRun(ctx, run.ID); err == nil {
				t.Fatal("failed gate completed run")
			}
			calls, err := state.ReadBudget(ctx, run.ID)
			if err != nil || calls != before {
				t.Fatal("failure wait consumed calls", calls, err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 1 {
				t.Fatal("failure invented work", attempts, err)
			}
			preserved, err := state.ReadBatch(ctx, gate.ID)
			if err != nil || !reflect.DeepEqual(preserved, gate) {
				t.Fatal("failed verdict rewritten", preserved, err)
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				step, err := tx.ReadStep(ctx, gate.StepID)
				if err != nil {
					return err
				}
				if step.CurrentAttemptID != "" {
					t.Fatal("gate borrowed producer as own worker", step)
				}
				previous, err := tx.ReadStep(ctx, producer.StepID)
				if err == nil && previous.Status != domain.StepAccepted {
					t.Fatal("surrounding progress invalidated", previous)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if err := service.Cancel(ctx, run.ID, "owner"); err != nil {
				t.Fatal(err)
			}
			if err := service.WaitForVerificationDecision(ctx, gate.StepID); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("failure wait revived cancellation", err)
			}
			cancelled, err := service.FinishRun(ctx, run.ID)
			if err != nil || cancelled.Status != domain.RunCancelled {
				t.Fatal("failed gate trapped cancellation", cancelled, err)
			}
		})
	}
}
