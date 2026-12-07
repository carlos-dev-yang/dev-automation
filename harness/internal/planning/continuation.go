package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type continuation struct {
	PreviousAttempt domain.AttemptID        `json:"previous_attempt"`
	PreviousReport  string                  `json:"previous_report"`
	ProgressRef     string                  `json:"progress_ref"`
	DecisionID      string                  `json:"decision_id"`
	Decision        *domain.DecisionDetails `json:"decision,omitempty"`
	Answer          string                  `json:"answer"`
}

func (c *Compiler) continuation(ctx context.Context, scope domain.InputScope) (*contextassembly.Summary, error) {
	if scope.Purpose == "work" || scope.Purpose == "evaluate" {
		return nil, nil
	}
	a := scope.Previous
	if a == nil || a.RunID != scope.Run.ID || a.StepID != scope.Step.ID || a.PlanRevision != scope.Run.PlanRevision || a.Status != domain.AttemptExited || !a.CleanupComplete {
		return nil, domain.ErrConflict
	}
	summary := continuation{PreviousAttempt: a.ID, PreviousReport: a.OutputRef}
	kind := "progress"
	switch scope.Purpose {
	case "decision_resume":
		d := scope.Decision
		if d == nil || d.RunID != scope.Run.ID || d.StepID != scope.Step.ID || d.PlanRevision != scope.Run.PlanRevision || d.AttemptID != a.ID || d.Status != "answered" || d.Answer == "" || !d.Details.Valid() {
			return nil, domain.ErrConflict
		}
		summary.DecisionID = d.ID
		summary.Decision = &d.Details
		summary.Answer = d.Answer
		summary.ProgressRef = d.ProgressRef
		kind = "decision"
	case "submission_finalize":
		r := scope.Receipt
		if r != nil && (r.RunID != scope.Run.ID || r.AttemptID != a.ID || r.Submission.Kind != "completed") {
			return nil, domain.ErrConflict
		}
		if r != nil {
			summary.ProgressRef = r.Submission.ProgressRef
		}
	default:
		return nil, domain.ErrUnsupported
	}
	raw, err := domain.EncodeStrict(summary)
	if err != nil {
		return nil, err
	}
	ref, err := c.saveBytes(ctx, raw)
	if err != nil {
		return nil, err
	}
	return &contextassembly.Summary{Kind: kind, Ref: ref, Text: raw}, nil
}
