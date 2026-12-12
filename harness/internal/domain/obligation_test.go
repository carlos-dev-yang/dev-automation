package domain

import (
	"slices"
	"testing"
)

func TestObligationFloor(t *testing.T) {
	w := WorkflowSettings{Name: "quick-code", Steps: []WorkflowStep{{Requirements: []string{"edit"}}}}
	r := IntakeRequest{Text: "완료 판정 수정"}
	if _, err := w.WithObligations(r, []string{"x"}); err == nil {
		t.Fatal("missing checks admitted")
	}
	for _, id := range []string{"valid-success", "false-success", "unaffected-exception"} {
		w.Steps[0].Checks = append(w.Steps[0].Checks, CheckSpec{ID: id, Required: true})
	}
	got, err := w.WithObligations(r, []string{"x"})
	if err != nil || !slices.Contains(got.Steps[0].Requirements, FalseSuccess) {
		t.Fatal(got, err)
	}
	if slices.Contains(w.Steps[0].Requirements, FalseSuccess) {
		t.Fatal("mutated settings")
	}
}
