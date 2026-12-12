package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestQuickRepairCauses(t *testing.T) {
	b := domain.EvaluationBatch{Status: "finished", Target: domain.Target{Kind: domain.TargetCommit}, Result: domain.EvaluationResult{Result: domain.Fail}}
	for _, tc := range []struct{ cause, want string }{{"implementation", "implementation"}, {"design", "design"}, {"authority", ""}, {"environment", ""}, {"evidence", ""}, {"", ""}} {
		b.Result.Reasons = []string{"arbitrary translated display"}
		b.Result.Issues = []domain.Issue{{Cause: tc.cause, Condition: "b", Verdict: domain.Fail}}
		if got := quickRepairCause(b); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	b.Result.Issues = nil
	b.Result.Reasons = []string{"check: unit"}
	if quickRepairCause(b) != "" {
		t.Fatal("inferred authority from prose")
	}
	b.SourceChanged = true
	b.Result.Issues = []domain.Issue{{Cause: "implementation", Condition: "unit", Verdict: domain.Fail}}
	if quickRepairCause(b) != "" {
		t.Fatal("source changed")
	}
}
func TestEnvironmentRecheck(t *testing.T) {
	b := domain.EvaluationBatch{Status: "finished", Target: domain.Target{Kind: domain.TargetCommit}, Result: domain.EvaluationResult{Issues: []domain.Issue{{Cause: "environment", Condition: "a", Verdict: domain.Inconclusive}}, Result: domain.Inconclusive, Reasons: []string{"environment: reviewer-a"}}}
	if !environmentOnly(b) {
		t.Fatal("environment routed to writer")
	}
	b.Result.Issues = append(b.Result.Issues, domain.Issue{Cause: "authority", Condition: "b", Verdict: domain.Fail})
	b.Result.Reasons = append(b.Result.Reasons, "authority: reviewer-b")
	if environmentOnly(b) {
		t.Fatal("mixed authority failure retried")
	}
}

func TestMixedCheckNoWrite(t *testing.T) {
	b := domain.EvaluationBatch{Status: "finished", Target: domain.Target{Kind: domain.TargetCommit}, Checks: []domain.CheckSpec{{ID: "bad", Required: true}, {ID: "broken", Required: true}}, CheckResults: []domain.CheckResult{{ID: "bad", Verdict: domain.Fail}, {ID: "broken", Verdict: domain.Error}}}
	b.Result, _ = b.CheckOutcome()
	if quickRepairCause(b) != "" {
		t.Fatal("mixed check results reissued writer", b.Result)
	}
}
