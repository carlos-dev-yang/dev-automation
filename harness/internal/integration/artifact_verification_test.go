package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestArtifactPlanAndGateVerifyFixedBodyWithoutInventingGitCandidate(t *testing.T) {
	ctx := context.Background()
	specs := []domain.StepSpec{
		{Name: "blueprint", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a"}},
		{Name: "gate", Kind: domain.StepGate, Role: "gate", WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a"}},
	}
	state, _, run := plannedRunWithSteps(t, specs)
	root := t.TempDir()
	fs, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(state, kernel.WithEvidence(fs))
	ids, _ := state.FindActionCandidates(ctx, 10)
	ref := evidence(t, fs, "immutable planning body")
	report := evidence(t, fs, "planner report and manifest")
	producer := finishWorker(t, state, svc, ids[0], false, report)
	target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}
	if err := svc.CaptureCandidate(ctx, producer.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Body: ref, Manifest: report, Report: report}); err != nil {
		t.Fatal(err)
	}
	observer := &targetInspection{} // Artifact verification must never ask Git for HEAD.
	driver := kernel.NewVerificationDriver(svc, nil, observer)
	for stage := 0; stage < 2; stage++ {
		if stage == 1 {
			if err := svc.AdvancePlan(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			ids, _ = state.FindActionCandidates(ctx, 10)
			if _, err := svc.Claim(ctx, ids[0]); err == nil {
				t.Fatal("gate created a worker")
			}
		}
		batch, err := svc.BeginVerification(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if stage == 0 {
			// A missing body must block allocation even when its manifest/report survive.
			if err := os.Remove(filepath.Join(root, "objects", ref.Hash)); err != nil {
				t.Fatal(err)
			}
			if err := driver.Advance(ctx, batch.ID); err == nil {
				t.Fatal("missing artifact allocated reviewer")
			}
			unchanged, _ := state.ReadBatch(ctx, batch.ID)
			if len(unchanged.Members) != 0 {
				t.Fatal(unchanged)
			}
			if restored := evidence(t, fs, "immutable planning body"); restored != ref {
				t.Fatal("fixture changed body identity")
			}
		}
		if stage == 1 {
			original, err := state.ReadCandidate(ctx, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			forged := original
			prior, err := state.Attempts(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range prior {
				if a.BatchID != "" {
					forged.AttemptID = a.ID
					break
				}
			}
			if forged.AttemptID == original.AttemptID {
				t.Fatal("fixture reviewer missing")
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, forged) }); err != nil {
				t.Fatal(err)
			}
			if err := driver.Advance(ctx, batch.ID); err == nil {
				t.Fatal("gate borrowed another producer")
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, original) }); err != nil {
				t.Fatal(err)
			}
		}
		if err := driver.Advance(ctx, batch.ID); err != nil {
			t.Fatal(err)
		}
		current, err := state.ReadBatch(ctx, batch.ID)
		if err != nil || len(current.Members) != 1 {
			t.Fatal(current, err)
		}
		if err := driver.Advance(ctx, batch.ID); err != nil {
			t.Fatal("uncollected evaluator did not wait", err)
		}
		collectArtifactReviewer(t, state, svc, fs, current, report)
		if stage == 1 {
			// Body integrity is observed again at fan-in, not only before evaluation.
			if err := os.WriteFile(filepath.Join(root, "objects", ref.Hash), []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := driver.Advance(ctx, batch.ID); err == nil {
				t.Fatal("changed body accepted after review")
			}
			if err := os.Remove(filepath.Join(root, "objects", ref.Hash)); err != nil {
				t.Fatal(err)
			}
			evidence(t, fs, "immutable planning body")
		}
		if err := driver.Advance(ctx, batch.ID); err != nil {
			t.Fatal(err)
		}
		finished, err := state.ReadBatch(ctx, batch.ID)
		if err != nil || finished.Status != "finished" || finished.Result.Result != domain.Pass || !finished.Target.Equal(target) {
			t.Fatal(finished, err)
		}
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 3 || observer.calls != 0 {
		t.Fatal("gate allocated extra worker or borrowed HEAD", attempts, observer.calls, err)
	}
	if _, err := svc.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("planning artifact and Gate 0 completed the implementation goal")
	}
	stillActive, err := state.ReadRun(ctx, run.ID)
	if err != nil || stillActive.Status != domain.RunActive {
		t.Fatal("plan acceptance became Run completion", stillActive, err)
	}
}
func collectArtifactReviewer(t *testing.T, state *sqlite.Store, svc *kernel.Service, fs *evidencefs.Store, b domain.EvaluationBatch, public domain.ArtifactRef) {
	t.Helper()
	ctx := context.Background()
	a := b.Members[0]
	effects, _ := state.PendingEffects(ctx, 20)
	for _, e := range effects {
		if e.Kind != "start_attempt" || e.AttemptID != a.AttemptID {
			continue
		}
		if _, err := svc.BeginStart(ctx, e.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordStart(ctx, e.ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: string(a.AttemptID)}}); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := domain.EncodeStrict(domain.Report{SchemaVersion: "v2", Role: a.Role, Target: b.Target, ContractHash: b.ContractHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: append([]string{}, b.Requirements...), Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{public.ID}})
	if err != nil {
		t.Fatal(err)
	}
	ref := evidence(t, fs, string(raw))
	if err := svc.RegisterEvidence(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordStopped(ctx, a.AttemptID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCollected(ctx, a.AttemptID, domain.CollectedResult{CleanupComplete: true, OutputRef: ref.ID}); err != nil {
		t.Fatal(err)
	}
}
