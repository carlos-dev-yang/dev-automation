package domain_test

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestWorkerDecisionReportMapsAllRequiredDecisionInformation(t *testing.T) {
	raw := []byte(`{"schema_version":"v2","intent":"needs_decision","summary":"blocked on API choice","progress_ref":"dirty:workspace:run","checks":[],"risks":[],"evidence_refs":[],"decision":{"question":"Which API?","options":["stable","preview"],"recommendation":"stable","impact":"Preview changes the supported runtime."}}`)
	report, err := domain.ParseWorkerReport(raw)
	if err != nil {
		t.Fatal(err)
	}
	submission, err := report.Submission("report:fixed")
	if err != nil {
		t.Fatal(err)
	}
	if submission.Kind != "needs_decision" || submission.Decision.Question != "Which API?" || len(submission.Decision.Options) != 2 || submission.Decision.Recommendation != "stable" || submission.Decision.Impact == "" || submission.ProgressRef != "dirty:workspace:run" {
		t.Fatalf("lost structured decision: %+v", submission)
	}
	if _, err := domain.ParseWorkerReport([]byte(`{"schema_version":"v2","intent":"needs_decision","summary":"ask","progress_ref":"dirty","checks":[],"risks":[],"evidence_refs":[]}`)); err == nil {
		t.Fatal("questionless decision accepted")
	}
	report.Intent = "completed"
	if _, err := report.Submission("report:fixed"); err == nil {
		t.Fatal("decision payload accepted as completion")
	}
}

// Optional worker-authored check/risk lists are not trusted verification results.
func TestMinimalWorkerReportPreservesDecisionBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, intent, decision string
		valid                  bool
	}{
		{"completed", "completed", "null", true},
		{"ask", "needs_decision", `{"question":"Which API?","options":[],"recommendation":"","impact":"Sets scope"}`, true},
		{"completed_with_question", "completed", `{"question":"Which API?","options":[],"recommendation":"","impact":"Sets scope"}`, false},
		{"decision_without_question", "needs_decision", `{"question":"","options":[],"recommendation":"","impact":"Sets scope"}`, false},
		{"decision_null", "needs_decision", "null", false},
		{"unknown_intent", "done", "null", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"schema_version":"v2","intent":"` + tc.intent + `","summary":"result","progress_ref":"checkpoint:1","evidence_refs":[],"artifact":null,"decision":` + tc.decision + `}`)
			report, err := domain.ParseWorkerReport(raw)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
			if tc.valid {
				if _, err := report.Submission("report:fixed"); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
