package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestObligationFloor(t *testing.T) {
	w := WorkflowSettings{Name: "quick-code", Steps: []WorkflowStep{{Requirements: []string{"edit"}}}}
	r := IntakeRequest{Text: "완료 판정 수정"}
	if r.DeepReview([]string{"x"}) {
		t.Fatal("wording alone raised the verification floor")
	}
	r.Routing = &RoutingRequest{Scope: &ScopeReview{Cost: "high", Verification: "deep"}}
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

func TestScopedDecisionFloor(t *testing.T) {
	const rule = `<!-- rd-decision {"id":"cap","version":"1","project":"p","workflow":"quick-code","topic":"caps","state":"approved","source":"docs/history.md","area":"src/api","until":10,"require_checks":["caps"]} -->
Reject lowercase.`
	w := WorkflowSettings{Name: "quick-code", Steps: []WorkflowStep{{Requirements: []string{"edit"}, Checks: []CheckSpec{{ID: "caps"}}}}}
	run := Run{CreatedAt: 9, Request: IntakeRequest{ProjectID: "p", Text: "edit"}}
	cfg := SettingsSnapshot{DecisionMarkdown: []string{rule}}
	for _, tc := range []struct {
		path string
		want bool
	}{{"src", true}, {"src/api", true}, {"src/api/x", true}, {"src/apis", false}, {"docs", false}} {
		paths := []string{tc.path}
		applied, err := cfg.ApplyDecisions(run, w, paths)
		if err != nil {
			t.Fatal(err)
		}
		final, err := applied.WithObligations(run.Request, paths)
		if err != nil || final.Steps[0].Checks[0].Required != tc.want || w.Steps[0].Checks[0].Required {
			t.Errorf("%s required=%v err=%v", tc.path, final.Steps[0].Checks[0].Required, err)
		}
	}
	paths := []string{"src/api"}
	applied, err := cfg.ApplyDecisions(run, w, paths)
	if err != nil {
		t.Fatal(err)
	}
	applied.Steps[0].Checks = nil
	if _, err := applied.WithObligations(run.Request, paths); !errors.Is(err, ErrUnsupported) {
		t.Fatal("missing approved check", err)
	}
	run.CreatedAt = 10
	expired, err := cfg.ApplyDecisions(run, w, paths)
	if err != nil || len(expired.Steps[0].Requirements) != 1 {
		t.Fatal("expired", err)
	}
	run.CreatedAt = 9
	cfg.DecisionMarkdown = append(cfg.DecisionMarkdown, strings.Replace(rule, `"caps","state"`, `"other","state"`, 1))
	if _, err := cfg.ApplyDecisions(run, w, paths); !errors.Is(err, ErrUnsupported) {
		t.Fatal("ambiguous identity", err)
	}
}
