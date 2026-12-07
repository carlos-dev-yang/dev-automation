package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestManagedEvaluatorsSubmitOnlyTheirOwnReportAndWaitForBothCollections(t *testing.T) {
	ctx := context.Background()
	state, _, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(state, kernel.WithEvidence(fs))
	app := api.NewManaged(svc, nil)
	ids, _ := state.FindActionCandidates(ctx, 10)
	ref := evidence(t, fs, "real candidate evidence")
	worker := finishWorker(t, state, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
	if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	members, err := svc.AllocateEvaluators(ctx, batch.ID)
	if err != nil || len(members) != 2 {
		t.Fatal(members, err)
	}
	original := evidence(t, fs, "CLI was stopped before emitting final report")
	executor := &lifecycleExecutor{ref: original, observation: domain.Observation{State: "running"}}
	driver := kernel.NewExecutionDriver(svc, executor)
	for index, member := range members {
		effects, _ := state.PendingEffects(ctx, 20)
		var started domain.Claim
		var effect domain.Effect
		for _, e := range effects {
			if e.AttemptID == member.ID && e.Kind == "start_attempt" {
				effect = e
			}
		}
		started, err = svc.BeginStart(ctx, effect.ID)
		if err != nil {
			t.Fatal(err)
		}
		report := domain.Report{SchemaVersion: "v2", Role: member.Role, Target: target, ContractHash: batch.ContractHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: append([]string{}, batch.Requirements...), Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{ref.ID}}
		raw, _ := json.Marshal(report)
		request := api.Request{SchemaVersion: "v2", CommandID: "evaluation-result", ProjectID: "p", Payload: raw}
		principal := api.Principal{AttemptToken: started.Token}
		// The role and candidate are derived from the credential, not tool arguments.
		forged := report
		forged.Role = "unissued-role"
		bad := request
		bad.Payload, _ = json.Marshal(forged)
		if _, err := app.Invoke(ctx, "submit", bad, principal); err == nil {
			t.Fatal("role impersonation")
		}
		accepted, err := app.Invoke(ctx, "submit", request, principal)
		if err != nil {
			t.Fatal("evaluator submission", err)
		}
		receipt := accepted.(domain.Receipt)
		if receipt.AttemptID != member.ID || receipt.Submission.ReportRef == "" {
			t.Fatal(receipt)
		}
		again, err := app.Invoke(ctx, "submit", request, principal)
		if err != nil || again.(domain.Receipt).ID != receipt.ID {
			t.Fatal("replay", again, err)
		}
		bad = request
		forged = report
		forged.Result = domain.Fail
		bad.Payload, _ = json.Marshal(forged)
		if _, err := app.Invoke(ctx, "submit", bad, principal); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("receipt replacement", err)
		}
		pending, _ := state.ReadBatch(ctx, batch.ID)
		if pending.Status != "evaluating" || pending.Members[index].Report.Valid() {
			t.Fatal("receipt became gate evidence before collection", pending)
		}
		if _, err := svc.FinishVerification(ctx, batch.ID, target); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("accepted before collection", err)
		}
		if err := svc.RecordStart(ctx, effect.ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: string(member.ID)}}); err != nil {
			t.Fatal(err)
		}
		executor.observation = domain.Observation{State: "running"}
		if err := driver.ReconcileRun(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
		attempts, _ := state.Attempts(ctx, run.ID)
		for _, a := range attempts {
			if a.ID == member.ID && (a.OutputRef != receipt.Submission.ReportRef || a.RawOutputRef != original.ID || a.Status != domain.AttemptExited || !a.TokenRevoked) {
				t.Fatal("collection did not preserve raw/received report", a)
			}
		}
		if index == 0 {
			if _, err := svc.FinishVerification(ctx, batch.ID, target); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("A substituted for B", err)
			}
		}
	}
	result, err := svc.FinishVerification(ctx, batch.ID, target)
	if err != nil || result.Result != domain.Pass || executor.stops != 2 || executor.collects != 2 {
		t.Fatal(result, executor, err)
	}
}
