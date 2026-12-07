package integration_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

type passCheck struct {
	ref     domain.ArtifactRef
	calls   int
	changed bool
}

func (r *passCheck) Execute(_ context.Context, request domain.CheckExecution) (domain.CheckResult, error) {
	r.calls++
	return domain.CheckResult{ID: request.Spec.ID, Target: request.Target, DefinitionHash: request.Spec.DefinitionHash, Verdict: domain.Pass, Output: r.ref, SourceChanged: r.changed}, nil
}
func (r *passCheck) Recover(ctx context.Context, request domain.CheckExecution) (domain.CheckResult, error) {
	return r.Execute(ctx, request)
}

type targetInspection struct {
	target domain.Target
	dirty  bool
	calls  int
}

func (o *targetInspection) ObserveTarget(_ context.Context, _ domain.Resource, _ string) (domain.TargetObservation, error) {
	o.calls++
	return domain.TargetObservation{Target: o.target, Dirty: o.dirty}, nil
}

func TestVerificationDriverWaitsForBothEvaluatorsAndFreshTargetObservation(t *testing.T) {
	for _, scenario := range []string{"pass", "changed_head", "dirty", "changed_before_evaluation"} {
		t.Run(scenario, func(t *testing.T) {
			state, _, run := plannedRunWithChecks(t, []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "trusted"}})
			ctx := context.Background()
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			seedOwnedResource(t, state, run)
			ids, _ := state.FindActionCandidates(ctx, 10)
			ref := evidence(t, fs, "observed check evidence")
			worker := finishWorker(t, state, svc, ids[0], false, ref)
			target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
			if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
				t.Fatal(err)
			}
			batch, err := svc.BeginVerification(ctx, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			checker := &passCheck{ref: ref}
			observer := &targetInspection{target: target}
			driver := kernel.NewVerificationDriver(svc, kernel.NewCheckDriver(svc, checker), observer)
			if err := driver.Advance(ctx, batch.ID); err != nil {
				t.Fatal(err)
			} // actual issued check
			if scenario == "changed_before_evaluation" {
				observer.target = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "new-head"}}
			}
			if err := driver.Advance(ctx, batch.ID); err != nil {
				t.Fatal(err)
			} // allocate independent A/B
			if scenario == "changed_before_evaluation" {
				final, err := state.ReadBatch(ctx, batch.ID)
				if err != nil || final.Status != "finished" || final.Result.Result != domain.Error || len(final.Members) != 0 {
					t.Fatal(final, err)
				}
				return
			}

			current, err := state.ReadBatch(ctx, batch.ID)
			if err != nil || len(current.Members) != 2 || checker.calls != 1 {
				t.Fatal(current, err)
			}
			effects, _ := state.PendingEffects(ctx, 20)
			for _, member := range current.Members {
				for _, effect := range effects {
					if effect.AttemptID == member.AttemptID && effect.Kind == "start_attempt" {
						if _, err := svc.BeginStart(ctx, effect.ID); err != nil {
							t.Fatal(err)
						}
						if err := svc.RecordStart(ctx, effect.ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: string(member.AttemptID)}}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			complete := func(member domain.EvaluationMember) {
				t.Helper()
				report := domain.Report{SchemaVersion: "v2", Role: member.Role, Target: target, ContractHash: batch.ContractHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: []string{}, Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{ref.ID}}
				raw, _ := json.Marshal(report)
				output := evidence(t, fs, string(raw))
				if err := svc.RegisterEvidence(ctx, output); err != nil {
					t.Fatal(err)
				}
				if err := svc.RecordStopped(ctx, member.AttemptID); err != nil {
					t.Fatal(err)
				}
				if err := svc.RecordCollected(ctx, member.AttemptID, domain.CollectedResult{CleanupComplete: true, OutputRef: output.ID}); err != nil {
					t.Fatal(err)
				}
			}
			complete(current.Members[0])
			if err := driver.Advance(ctx, batch.ID); err != nil {
				t.Fatal(err)
			}
			pending, _ := state.ReadBatch(ctx, batch.ID)
			if pending.Status == "finished" || observer.calls != 1 {
				t.Fatal("single evaluator accepted", pending)
			}
			complete(current.Members[1])
			if scenario == "changed_head" {
				observer.target = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "other-head"}}
			}
			observer.dirty = scenario == "dirty"
			if err := driver.Advance(ctx, batch.ID); err != nil {
				t.Fatal(err)
			}
			final, err := state.ReadBatch(ctx, batch.ID)
			if err != nil || final.Status != "finished" || observer.calls != 2 {
				t.Fatal(final, err)
			}
			expected := domain.Pass
			if scenario != "pass" {
				expected = domain.Error
			}
			if final.Result.Result != expected {
				t.Fatal("fresh source ignored", final)
			}
		})
	}
}

func TestVerificationDriverStopsRemainingChecksAfterSourceMutation(t *testing.T) {
	specs := []domain.CheckSpec{}
	for _, id := range []string{"first", "second"} {
		specs = append(specs, domain.CheckSpec{ID: id, Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "trusted"})
	}
	state, svc, _, batch, ref := checkFixtureWithSpecs(t, specs)
	runner := &passCheck{ref: ref, changed: true}
	observer := &targetInspection{target: batch.Target, dirty: true}
	driver := kernel.NewVerificationDriver(svc, kernel.NewCheckDriver(svc, runner), observer)
	for range 3 {
		if err := driver.Advance(context.Background(), batch.ID); err != nil {
			t.Fatal(err)
		}
	}
	final, err := state.ReadBatch(context.Background(), batch.ID)
	if err != nil || final.Status != "finished" || final.Result.Result != domain.Error || len(final.Members) != 0 || runner.calls != 1 {
		t.Fatal(final, runner.calls, err)
	}
}
