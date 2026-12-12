package integration_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"testing"
)

func TestRepairAfterReopenUsesStoredEvidence(t *testing.T) {
	for _, mode := range []string{"confirmed", "mixed", "missing", "cancelled", "lost_after_queue", "cancel_after_queue", "limit_after_queue"} {
		t.Run(mode, func(t *testing.T) { repairAfterReopen(t, mode) })
	}
}
func repairAfterReopen(t *testing.T, mode string) {
	ctx := t.Context()
	req := domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "one", ProjectID: "p", RepoID: "r", Text: "change", Goal: domain.GoalValidated, Routing: &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"x"}}}}
	checks := []domain.CheckSpec{}
	for _, id := range []string{"content", "quality"} {
		checks = append(checks, domain.CheckSpec{ID: id, Version: "1", Command: "check", Required: true, TimeoutMillis: 1000, DefinitionHash: "hash-" + id})
	}
	store, _, run := plannedRunForRequest(t, req, []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}, Checks: checks}})
	fs, e := evidencefs.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, e := store.FindActionCandidates(ctx, 10)
	if e != nil {
		t.Fatal(e)
	}
	ref := evidence(t, fs, "candidate")
	a := finishWorker(t, store, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
	if e := svc.CaptureCandidate(ctx, a.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); e != nil {
		t.Fatal(e)
	}
	b, e := svc.BeginVerification(ctx, ids[0])
	if e != nil {
		t.Fatal(e)
	}
	for n, spec := range checks {
		if _, e := svc.BeginCheck(ctx, b.ID, spec.ID); e != nil {
			t.Fatal(e)
		}
		v := domain.Fail
		if n == 1 && mode == "mixed" {
			v = domain.Error
		}
		if e := svc.RecordCheck(ctx, b.ID, domain.CheckResult{ID: spec.ID, Target: target, DefinitionHash: spec.DefinitionHash, Verdict: v, Output: ref}); e != nil {
			t.Fatal(e)
		}
	}
	outcome, e := svc.FinishVerification(ctx, b.ID, target)
	if e != nil || outcome.Result != domain.Fail || len(outcome.Issues) != 2 {
		t.Fatal(outcome, e)
	}
	if mode == "mixed" && outcome.Issues[1].Verdict != domain.Error {
		t.Fatal("lost collection error")
	}
	if mode == "missing" {
		if e := store.Transact(ctx, func(tx ports.StateTx) error {
			saved, err := tx.ReadBatch(ctx, b.ID)
			if err != nil {
				return err
			}
			saved.CheckResults = saved.CheckResults[:1]
			return tx.CASBatch(ctx, saved, saved.Version)
		}); e != nil {
			t.Fatal(e)
		}
	}
	if mode == "cancelled" {
		if e := svc.Cancel(ctx, run.ID, "owner"); e != nil {
			t.Fatal(e)
		}
	}
	budget, e := store.ReadBudget(ctx, run.ID)
	if e != nil {
		t.Fatal(e)
	}
	fresh := testService(store, kernel.WithEvidence(fs))
	executor := &lifecycleExecutor{ref: ref}
	driver := kernel.NewRunDriver(fresh, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(fresh, executor), Verification: kernel.NewVerificationDriver(fresh, kernel.NewCheckDriver(fresh, &passCheck{ref: ref}), &targetInspection{target: target})})
	if _, e := driver.Advance(ctx, run.ID, true); e != nil {
		t.Fatal(e)
	}
	events, e := store.Events(ctx, run.ID, 0)
	if e != nil {
		t.Fatal(e)
	}
	queued := false
	for _, event := range events {
		if event.Kind == "repair.implementation" {
			queued = true
		}
	}
	after, e := store.ReadBudget(ctx, run.ID)
	if e != nil || after != budget || executor.starts != 0 || queued != (mode == "confirmed" || mode == "lost_after_queue" || mode == "cancel_after_queue" || mode == "limit_after_queue") {
		t.Fatal(mode, "queued", queued, budget, after, e)
	}
	attempts, e := store.Attempts(ctx, run.ID)
	if e != nil || len(attempts) != 1 {
		t.Fatal("unexpected attempts", attempts, e)
	}

	if !queued || mode == "confirmed" {
		return
	}
	switch mode {
	case "lost_after_queue":
		e = store.Transact(ctx, func(tx ports.StateTx) error {
			saved, err := tx.ReadBatch(ctx, b.ID)
			if err != nil {
				return err
			}
			saved.CheckResults = saved.CheckResults[:1]
			return tx.CASBatch(ctx, saved, saved.Version)
		})
	case "cancel_after_queue":
		e = svc.Cancel(ctx, run.ID, "owner")
	case "limit_after_queue":
		budget.Limit = budget.Spent + budget.Reserved + budget.GateReserve
		e = store.Transact(ctx, func(tx ports.StateTx) error { return tx.WriteBudget(ctx, run.ID, budget) })
	}
	if e != nil {
		t.Fatal(e)
	}
	reopened := testService(store, kernel.WithEvidence(fs))
	_, err := reopened.Claim(ctx, ids[0])
	if err == nil {
		t.Fatal("new writer despite changed conditions")
	}
	if mode == "lost_after_queue" && !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	if mode == "limit_after_queue" && !errors.Is(err, domain.ErrBudgetExhausted) {
		t.Fatal(err)
	}
	after, e = store.ReadBudget(ctx, run.ID)
	if e != nil || after != budget {
		t.Fatal("reservation escaped", e, after, budget)
	}
	attempts, e = store.Attempts(ctx, run.ID)
	if e != nil || len(attempts) != 1 {
		t.Fatal("unexpected writer", e)
	}
}
