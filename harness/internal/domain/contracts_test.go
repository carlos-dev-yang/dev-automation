package domain_test

import (
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// T05/T19: stopping is an intent, cancellation wins over a late successful worker.
func TestCancelCannotBecomeCompleted(t *testing.T) {
	facts := domain.TransitionFacts{PlanReady: true, DependenciesReady: true, ExecutionAuthorized: true,
		ExecutionStopped: true, ExecutionCleanupComplete: true, EvidenceReady: true, TargetValid: true,
		CycleRecorded: true, GoalSatisfied: true}
	state := domain.RunIntake
	for _, next := range []domain.RunStatus{domain.RunPlanning, domain.RunActive, domain.RunStopping} {
		if err := domain.CheckRunTransition(state, next, facts); err != nil {
			t.Fatal(err)
		}
		state = next
	}
	facts.CancelRequested = true
	if err := domain.CheckRunTransition(state, domain.RunDone, facts); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("late PASS permitted: %v", err)
	}
	facts.ExecutionStopped = false
	if err := domain.CheckRunTransition(state, domain.RunCancelled, facts); err == nil {
		t.Fatal("cancel finalized while writer may be alive")
	}
	facts.ExecutionStopped = true
	if err := domain.CheckRunTransition(state, domain.RunCancelled, facts); err != nil {
		t.Fatal(err)
	}
	if err := domain.CheckRunTransition(domain.RunCancelled, domain.RunActive, facts); err == nil {
		t.Fatal("terminal Run resurrected")
	}
}

// T03/T20: commit finalization is a bounded purpose, and a gate has no worker.
func TestWorkFinalizationAndGateTransitions(t *testing.T) {
	f := domain.TransitionFacts{PlanReady: true, DependenciesReady: true, ExecutionAuthorized: true,
		ExecutionStopped: true, ExecutionCleanupComplete: true, EvidenceReady: true, TargetValid: true,
		CycleRecorded: true, ReservationHeld: true, FinalizationEligible: true, VerdictValid: true}
	for _, edge := range [][2]domain.StepStatus{{domain.StepPending, domain.StepReady}, {domain.StepReady, domain.StepRunning},
		{domain.StepRunning, domain.StepSubmitting}, {domain.StepSubmitting, domain.StepReady},
		{domain.StepSubmitting, domain.StepVerifying}, {domain.StepVerifying, domain.StepAccepted}} {
		if err := domain.CheckStepTransition(domain.StepWork, edge[0], edge[1], f); err != nil {
			t.Fatalf("%v: %v", edge, err)
		}
	}
	f.FinalizationsAllocated = 1
	if err := domain.CheckStepTransition(domain.StepWork, domain.StepSubmitting, domain.StepReady, f); err == nil {
		t.Fatal("second automatic finalization allowed")
	}
	if err := domain.CheckStepTransition(domain.StepGate, domain.StepReady, domain.StepRunning, f); err == nil {
		t.Fatal("gate allocated a worker")
	}
	if err := domain.CheckStepTransition(domain.StepGate, domain.StepReady, domain.StepVerifying, f); err != nil {
		t.Fatal(err)
	}
	f.CycleRecorded = false
	if err := domain.CheckStepTransition(domain.StepGate, domain.StepReady, domain.StepVerifying, f); err == nil {
		t.Fatal("verification without durable cycle")
	}
}

// T09/T10: both independent reports must describe this exact target with actual evidence.
func TestAcceptanceRequiresBothReportsAndEvidence(t *testing.T) {
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "repo", OID: "commit-1"}}
	expected := domain.EvaluationContract{Target: target, ContractHash: "sha256:contract", Roles: []string{"a", "b"}, Requirements: []string{"VR-1"}}
	makeReport := func(role string) domain.Report {
		return domain.Report{Role: role, Target: target, ContractHash: expected.ContractHash,
			Result: domain.Pass, Coverage: domain.Coverage{Reviewed: []string{"VR-1"}, Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{"evidence-1"}}
	}
	a, b := makeReport("a"), makeReport("b")
	evidence := map[string]bool{"evidence-1": true}
	if got := domain.Evaluate(expected, []domain.Report{a, b}, evidence); got.Result != domain.Pass {
		t.Fatalf("valid reports rejected: %+v", got)
	}
	if got := domain.Evaluate(expected, []domain.Report{a}, evidence); got.Result == domain.Pass {
		t.Fatal("missing B accepted")
	}
	if got := domain.Evaluate(expected, []domain.Report{a, b}, nil); got.Result == domain.Pass {
		t.Fatal("missing evidence accepted")
	}
	b.Findings = []domain.Finding{{Severity: domain.Critical, Message: "unbounded retry"}}
	if got := domain.Evaluate(expected, []domain.Report{a, b}, evidence); got.Result != domain.Fail {
		t.Fatalf("critical finding not failed: %+v", got)
	}
	b = makeReport("b")
	b.Target = domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: "plan", ContentHash: "sha256:new"}}
	if got := domain.Evaluate(expected, []domain.Report{a, b}, evidence); got.Result == domain.Pass {
		t.Fatal("different subject accepted")
	}
}

func TestArtifactTargetAndReportPresence(t *testing.T) {
	valid := []byte(`{"schema_version":"v2","role":"b","target":{"kind":"artifact","artifact":{"artifact_id":"plan","content_hash":"sha256:plan"}},"contract_hash":"sha256:contract","result":"PASS","coverage":{"reviewed":["VR-1"],"unreviewed":[]},"findings":[],"evidence_refs":["e"]}`)
	r, err := domain.ParseReport(valid)
	if err != nil {
		t.Fatal(err)
	}
	expected := domain.EvaluationContract{Target: r.Target, ContractHash: r.ContractHash, Roles: []string{"b"}, Requirements: []string{"VR-1"}}
	if got := domain.Evaluate(expected, []domain.Report{r}, map[string]bool{"e": true}); got.Result != domain.Pass {
		t.Fatalf("artifact rejected: %+v", got)
	}
	for _, raw := range []string{`{}`, `{"result":"PASS","result":"FAIL"}`, string(valid) + `{}`, `{"result":"PASS","surprise":true}`} {
		if _, err := domain.ParseReport([]byte(raw)); err == nil {
			t.Fatalf("invalid report accepted: %s", raw)
		}
	}
	r.Findings = nil
	if got := domain.Evaluate(expected, []domain.Report{r}, map[string]bool{"e": true}); got.Result == domain.Pass {
		t.Fatal("absent findings treated as zero defects")
	}
}

// T17: reservations and unknown usage cannot manufacture budget.
func TestBudgetReservationAndUnknownSettlement(t *testing.T) {
	b := domain.Budget{Limit: 100, GateReserve: 30}
	if err := b.Reserve(71, false); !errors.Is(err, domain.ErrBudgetExhausted) {
		t.Fatalf("gate reserve consumed: %v", err)
	}
	if err := b.Reserve(60, false); err != nil {
		t.Fatal(err)
	}
	b.Settle(60, domain.KnownInt64{})
	if b.Reserved != 60 || b.Spent != 0 {
		t.Fatalf("unknown treated as free: %+v", b)
	}
	b.Settle(60, domain.KnownInt64{Known: true, Value: 80})
	if b.Spent != 80 || b.Reserved != 0 {
		t.Fatalf("actual overrun hidden: %+v", b)
	}
	if err := b.Reserve(30, true); !errors.Is(err, domain.ErrBudgetExhausted) {
		t.Fatalf("overrun ignored: %v", err)
	}
}

func FuzzReportNeverPanics(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"result":"PASS"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			t.Skip()
		}
		_, _ = domain.ParseReport(b)
	})
}

// T03/T06: unknown is not a failed start that can be blindly retried.
func TestUnknownExecutionMustBeObserved(t *testing.T) {
	for _, edge := range [][2]domain.AttemptStatus{{domain.AttemptAllocated, domain.AttemptStarting}, {domain.AttemptStarting, domain.AttemptUnknown}} {
		if err := domain.CheckAttemptTransition(edge[0], edge[1], domain.ExecutionFacts{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := domain.CheckAttemptTransition(domain.AttemptUnknown, domain.AttemptStarting, domain.ExecutionFacts{}); err == nil {
		t.Fatal("unknown execution restarted")
	}
	if err := domain.CheckAttemptTransition(domain.AttemptUnknown, domain.AttemptCollecting, domain.ExecutionFacts{}); err == nil {
		t.Fatal("unknown execution collected as stopped")
	}
	f := domain.ExecutionFacts{Stopped: true, Collected: true, CleanupComplete: true}
	if err := domain.CheckAttemptTransition(domain.AttemptUnknown, domain.AttemptCollecting, f); err != nil {
		t.Fatal(err)
	}
	if err := domain.CheckAttemptTransition(domain.AttemptCollecting, domain.AttemptExited, f); err != nil {
		t.Fatal(err)
	}
	if err := domain.CheckAttemptTransition(domain.AttemptExited, domain.AttemptRunning, f); err == nil {
		t.Fatal("exited attempt reused")
	}
}

func TestCompletionGoalDoesNotConflatePRWithMerge(t *testing.T) {
	f := domain.CompletionFacts{FinalAccepted: true, RequiredEvidenceReady: true, ExecutionQuiescent: true, PRReady: true, Synced: true}
	if !domain.GoalSatisfied(domain.GoalPRReady, f) {
		t.Fatal("PR goal not met")
	}
	if domain.GoalSatisfied(domain.GoalMerged, f) {
		t.Fatal("PR treated as merged")
	}
	f.IntegrationConfirmed = true
	if !domain.GoalSatisfied(domain.GoalMerged, f) {
		t.Fatal("actual integration ignored")
	}
	f.RequiredEvidenceReady = false
	if domain.GoalSatisfied(domain.GoalMerged, f) {
		t.Fatal("lost evidence accepted")
	}
}

func TestReviewRegressionsCannotBypassAcceptanceOrWait(t *testing.T) {
	raw := []byte(`{"schema_version":"v2","role":"a","target":{"kind":"commit","commit":{"repo_id":"r","oid":"c"}},"contract_hash":"h","result":"FAIL","RESULT":"PASS","coverage":{"reviewed":[],"unreviewed":[]},"findings":[],"evidence_refs":[]}`)
	if _, err := domain.ParseReport(raw); err == nil {
		t.Error("case alias overwrote FAIL")
	}
	f := domain.TransitionFacts{ReplanAuthorized: true, ExecutionStopped: true, ExecutionCleanupComplete: true, PlanReady: true}
	if err := domain.CheckRunTransition(domain.RunWaiting, domain.RunPlanning, f); err == nil {
		t.Error("unresolved wait escaped through planning")
	}
	f.EvidenceReady = true
	f.TargetValid = true
	f.CycleRecorded = true
	if err := domain.CheckStepTransition(domain.StepGate, domain.StepReady, domain.StepVerifying, f); err == nil {
		t.Error("gate entered verification without execution authorization")
	}
}
