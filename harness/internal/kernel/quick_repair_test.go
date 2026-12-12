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
