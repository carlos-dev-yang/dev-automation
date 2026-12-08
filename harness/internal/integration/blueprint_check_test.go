package integration_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/artifactcheck"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type rejectCheckRecord struct{ ports.StateStore }
type rejectCheckRecordTx struct{ ports.StateTx }

func (s rejectCheckRecord) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectCheckRecordTx{tx}) })
}
func (rejectCheckRecordTx) CASBatch(context.Context, domain.EvaluationBatch, int64) error {
	return errors.New("injected verdict transaction failure")
}

type rejectCheckOutput struct{ ports.EvidenceStore }

func (rejectCheckOutput) Finalize(context.Context, domain.StagedArtifact) (domain.ArtifactRef, error) {
	return domain.ArtifactRef{}, errors.New("injected output evidence failure")
}

func TestBlueprintArtifactCheckUsesCommonEffectAndRecoversWithoutExecution(t *testing.T) {
	for _, mode := range []string{"valid", "invalid", "record_lost", "output_lost", "body_missing", "native_unavailable", "unsupported_version", "unsupported_hash", "unsupported_args"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			spec := artifactcheck.BlueprintSpec()
			unsupported := mode == "unsupported_version" || mode == "unsupported_hash" || mode == "unsupported_args"
			switch mode {
			case "unsupported_version":
				spec.Version = "future"
			case "unsupported_hash":
				spec.DefinitionHash = "different"
			case "unsupported_args":
				spec.Args = []string{"skip-check"}
			}
			fast := domain.CheckSpec{ID: "fast", Version: "1", Command: "go", TimeoutMillis: 1000, Required: true, DefinitionHash: "approved"}
			specs := []domain.StepSpec{{Name: "blueprint", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{spec}}}
			state, _, run := plannedRunWithSteps(t, specs, func(run domain.Run, plan *domain.Plan) {
				plan.Workflow = "dev-feature"
				plan.Phase = "planning"
				plan.BlueprintBoundary = &domain.BlueprintBoundary{RunID: run.ID, PlanRevision: run.PlanRevision, Paths: []string{"a.go"}, Checks: []domain.CheckSpec{fast}, MaxRecoveryAttempts: 1}
			})
			root := t.TempDir()
			fs, err := evidencefs.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			b := domain.Blueprint{SchemaVersion: "blueprint-v1", RunID: run.ID, PlanRevision: run.PlanRevision, Goals: []string{"implement a"}, NonGoals: []string{}, AcceptanceRequirements: []domain.BlueprintRequirement{{ID: "VR-1", Expectation: "a returns expected result", EvidenceKind: "check"}}, Slices: []domain.BlueprintSlice{{ID: "a", Goal: "implement a", Paths: []string{"a.go"}, DependsOn: []string{}, VRIDs: []string{"VR-1"}, DoneConditions: []domain.BlueprintCondition{{VRID: "VR-1", Expectation: "a returns expected result", Checks: []string{"fast"}}}, FastChecks: []string{"fast"}}}, CheckpointGroups: []domain.BlueprintCheckpoint{}, FullChecks: []string{"fast"}, FinalReviewScope: []string{"VR-1"}, UnresolvedDecisions: []string{}, RecoveryAttempts: 1}
			if mode == "invalid" {
				b.Slices[0].Paths = []string{"not-approved.go"}
			}
			raw, err := domain.EncodeStrict(b)
			if err != nil {
				t.Fatal(err)
			}
			body := evidence(t, fs, string(raw))
			ref := evidence(t, fs, "proposal envelope")
			ids, _ := state.FindActionCandidates(ctx, 10)
			a := finishWorker(t, state, svc, ids[0], false, ref)
			target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}
			if err := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{Body: body, Target: target, Manifest: ref, Report: ref, OwnershipKnown: true}); err != nil {
				t.Fatal(err)
			}
			batch, err := svc.BeginVerification(ctx, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			if mode == "body_missing" {
				if err := os.Remove(filepath.Join(root, "objects", body.Hash)); err != nil {
					t.Fatal(err)
				}
			}
			driver := kernel.NewCheckDriver(svc, nil, kernel.WithArtifactChecks(artifactcheck.New(fs)))
			if unsupported {
				if err := driver.Execute(ctx, batch.ID, spec.ID); err == nil {
					t.Fatal("unsupported native definition accepted")
				}
				effects, err := state.RunEffects(ctx, run.ID)
				if err != nil {
					t.Fatal(err)
				}
				for _, effect := range effects {
					if effect.Kind == "run_check" && effect.State != "pending" {
						t.Fatal("unsupported native definition was issued", effect.State)
					}
				}
				if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
				cancelled, err := svc.FinishRun(ctx, run.ID)
				if err != nil || cancelled.Status != domain.RunCancelled {
					t.Fatal("unsupported definition blocked cancellation", cancelled, err)
				}
				return
			}
			if mode == "native_unavailable" {
				unavailable := kernel.NewCheckDriver(svc, nil)
				if err := unavailable.Execute(ctx, batch.ID, spec.ID); err == nil {
					t.Fatal("missing native capability accepted")
				}
				effects, err := state.RunEffects(ctx, run.ID)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range effects {
					if e.Kind == "run_check" && e.State != "pending" {
						t.Fatal("unsupported check was issued", e)
					}
				}
			}
			if mode == "record_lost" || mode == "output_lost" {
				faulty := testService(rejectCheckRecord{state}, kernel.WithEvidence(fs))
				native := artifactcheck.New(fs)
				if mode == "output_lost" {
					faulty = svc
					native = artifactcheck.New(rejectCheckOutput{fs})
				}
				if err := kernel.NewCheckDriver(faulty, nil, kernel.WithArtifactChecks(native)).Execute(ctx, batch.ID, spec.ID); err == nil {
					t.Fatal("lost DB commit returned success")
				}
				before, err := state.ReadBatch(ctx, batch.ID)
				if err != nil || len(before.CheckResults) != 0 {
					t.Fatal("partial result accepted", before, err)
				}
				if err := driver.Recover(ctx, batch.ID, spec.ID); err != nil {
					t.Fatal(err)
				}
			} else if err := driver.Execute(ctx, batch.ID, spec.ID); err != nil {
				t.Fatal(err)
			}
			checked, err := state.ReadBatch(ctx, batch.ID)
			if err != nil || len(checked.CheckResults) != 1 {
				t.Fatal(checked, err)
			}
			expected := domain.Pass
			if mode == "invalid" {
				expected = domain.Fail
			}
			if mode == "body_missing" {
				expected = domain.Error
			}
			result := checked.CheckResults[0]
			if result.Verdict != expected || !result.Target.Equal(target) || !result.Output.Valid() {
				t.Fatal(result)
			}
			if err := fs.Verify(ctx, result.Output); err != nil {
				t.Fatal(err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 1 {
				t.Fatal("native check spawned an Attempt", attempts, err)
			}
			resources, err := state.Resources(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, resource := range resources {
				if resource.Kind == "check_capture" {
					t.Fatal("native check allocated process capture")
				}
			}
			if mode != "body_missing" {
				if err := kernel.NewVerificationDriver(svc, driver, nil).Advance(ctx, batch.ID); err != nil {
					t.Fatal(err)
				}
				finished, _ := state.ReadBatch(ctx, batch.ID)
				if finished.Status != "finished" || finished.Result.Result != expected {
					t.Fatal(finished)
				}
			}
			if _, err := svc.FinishRun(ctx, run.ID); err == nil {
				t.Fatal("machine blueprint check completed implementation")
			}
		})
	}
}
