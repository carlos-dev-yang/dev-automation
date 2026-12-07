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
