package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestQuickRepairCauses(t *testing.T) {
	b := domain.EvaluationBatch{Status: "finished", Target: domain.Target{Kind: domain.TargetCommit}, Result: domain.EvaluationResult{Result: domain.Fail}}
	for reason, want := range map[string]string{"authority: b": "", "environment: b": "", "evidence: a": "", "design: b": "design", "check: unit": "implementation", "critical finding: b": "", "candidate_changed_after_verification": ""} {
		b.Result.Reasons = []string{reason}
		if got := quickRepairCause(b); got != want {
			t.Fatal(reason, got)
		}
	}
	b.SourceChanged = true
	b.Result.Reasons = []string{"check: unit"}
	if quickRepairCause(b) != "" {
		t.Fatal("source changed")
	}
}
func TestEnvironmentRecheck(t *testing.T) {
	b := domain.EvaluationBatch{Status: "finished", Target: domain.Target{Kind: domain.TargetCommit}, Result: domain.EvaluationResult{Result: domain.Inconclusive, Reasons: []string{"environment: reviewer-a"}}}
	if !environmentOnly(b) {
		t.Fatal("environment routed to writer")
	}
	b.Result.Reasons = append(b.Result.Reasons, "authority: reviewer-b")
	if environmentOnly(b) {
		t.Fatal("mixed authority failure retried")
	}
}
