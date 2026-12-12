package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestCorrectionPreservesCoveredRisk(t *testing.T) {
	gate := domain.StepSpec{Requirements: []string{domain.IntentReview, domain.FalseSuccess}}
	for _, id := range []string{"valid-success", "false-success", "unaffected-exception"} {
		gate.Checks = append(gate.Checks, domain.CheckSpec{ID: id, Required: true})
	}
	s := domain.InputScope{Plan: domain.Plan{Steps: []domain.StepSpec{gate}}, Corrections: []domain.Correction{{Answer: "권한 변경"}, {Answer: "retain wording"}}}
	if err := reviewCorrectionRisk(s); err != nil {
		t.Fatal(err)
	}
	s.Plan.Steps[0].Checks[2].Required = false
	if reviewCorrectionRisk(s) == nil {
		t.Fatal("lost exception")
	}
}
