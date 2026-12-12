package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type continuation struct {
	Corrections             []domain.Correction              `json:"corrections,omitempty"`
	PlanningRetry           *domain.PlanningRetrySource      `json:"planning_retry,omitempty"`
	PlanningFailureEvidence []verificationEvidence           `json:"planning_failure_evidence,omitempty"`
	Improvement             *domain.ImprovementAuthorization `json:"improvement,omitempty"`
	DevelopmentTask         *developmentTask                 `json:"development_task,omitempty"`
	PlanningTask            *planningTask                    `json:"planning_task,omitempty"`
	PlanningContext         *domain.PlanningContext          `json:"planning_context,omitempty"`
	PlanningBody            string                           `json:"planning_body,omitempty"`
	AcceptedProgress        *domain.Candidate                `json:"accepted_progress,omitempty"`
	PreviousAttempt         domain.AttemptID                 `json:"previous_attempt"`
	PreviousReport          string                           `json:"previous_report"`
	ProgressRef             string                           `json:"progress_ref"`
	DecisionID              string                           `json:"decision_id"`
	Decision                *domain.DecisionDetails          `json:"decision,omitempty"`
	Answer                  string                           `json:"answer"`
	Verification            *verificationSummary             `json:"verification,omitempty"`
}

type verificationSummary struct {
	Batch    domain.EvaluationBatch `json:"batch"`
	Evidence []verificationEvidence `json:"evidence"`
}
type verificationEvidence struct {
	Ref  domain.ArtifactRef `json:"ref"`
	Text string             `json:"text"`
}

func (c *Compiler) continuation(ctx context.Context, scope domain.InputScope) (*contextassembly.Summary, error) {
	if scope.Purpose == "evaluate" {
		return c.acceptanceSummary(ctx, scope)
	}
	summary, err := c.progressSummary(ctx, scope)
	if err != nil {
		return nil, err
	}
	summary.Corrections = scope.Corrections
	summary.Improvement = scope.Run.Improvement
	if scope.Purpose == "work" {
		if scope.DesignFailure != nil {
			summary.Verification, err = c.verificationSummary(ctx, *scope.DesignFailure)
			if err != nil {
				return nil, err
			}
			return c.saveContinuation(ctx, summary, "progress")
		}
		if len(scope.Corrections) == 0 && scope.Progress == nil && scope.PlanningContext == nil && summary.PlanningTask == nil && summary.DevelopmentTask == nil && summary.Improvement == nil {
			return nil, nil
		}
		return c.saveContinuation(ctx, summary, "progress")
	}
	a := scope.Previous
	if a == nil || a.RunID != scope.Run.ID || a.StepID != scope.Step.ID || a.PlanRevision != scope.Run.PlanRevision || a.Status != domain.AttemptExited || !a.CleanupComplete {
		return nil, domain.ErrConflict
	}
	summary.PreviousAttempt = a.ID
	summary.PreviousReport = a.OutputRef
	kind := "progress"
	switch scope.Purpose {
	case "repair":
		return c.repairSummary(ctx, scope, summary)
	case "decision_resume":
		if err := c.decisionContinuation(ctx, scope, &summary); err != nil {
			return nil, err
		}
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
	return c.saveContinuation(ctx, summary, kind)
}

func (c *Compiler) saveContinuation(ctx context.Context, summary continuation, kind string) (*contextassembly.Summary, error) {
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

func (c *Compiler) verificationSummary(ctx context.Context, b domain.EvaluationBatch) (*verificationSummary, error) {
	summary := &verificationSummary{Batch: b, Evidence: []verificationEvidence{}}
	refs := []domain.ArtifactRef{}
	for _, check := range b.CheckResults {
		if check.Verdict != domain.Pass || check.SourceChanged {
			refs = append(refs, check.Output)
		}
	}
	for _, member := range b.Members {
		refs = append(refs, member.Report)
	}
	for _, ref := range refs {
		raw, err := c.store.Read(ctx, ref)
		if err != nil {
			return nil, err
		}
		summary.Evidence = append(summary.Evidence, verificationEvidence{Ref: ref, Text: string(raw)})
	}
	return summary, nil
}

func (c *Compiler) failedContinuation(ctx context.Context, scope domain.InputScope) (*verificationSummary, error) {
	d, b := scope.Decision, scope.PreviousBatch
	if d.VerificationBatchID == "" {
		if b != nil {
			return nil, domain.ErrConflict
		}
		return nil, nil
	}
	if b == nil || b.ID != scope.Step.CurrentBatchID || d.VerificationBatchID != b.ID || b.RunID != scope.Run.ID || b.StepID != scope.Step.ID || b.PlanRevision != scope.Run.PlanRevision || b.Generation != scope.Generation || b.ContractHash != scope.Plan.ContractHash || b.Status != "finished" || !b.Result.Result.Valid() || b.Result.Result == domain.Pass {
		return nil, domain.ErrConflict
	}
	return c.verificationSummary(ctx, *b)
}

func (c *Compiler) progressSummary(ctx context.Context, scope domain.InputScope) (continuation, error) {
	summary := continuation{PlanningRetry: scope.Plan.PlanningRetry, AcceptedProgress: scope.Progress, PlanningContext: scope.PlanningContext}
	for _, ref := range scope.Plan.PlanningRetry.EvidenceRefs() {
		if ref == scope.Plan.PlanningRetry.ParentSnapshot {
			continue
		}
		raw, err := c.store.Read(ctx, ref)
		if err != nil {
			return summary, err
		}
		summary.PlanningFailureEvidence = append(summary.PlanningFailureEvidence, verificationEvidence{Ref: ref, Text: string(raw)})
	}
	var err error
	summary.DevelopmentTask, err = c.developmentTask(ctx, scope)
	if err != nil {
		return summary, err
	}
	summary.PlanningTask, err = c.planningTask(scope)
	if err != nil {
		return summary, err
	}
	if scope.PlanningContext != nil {
		raw, err := c.store.Read(ctx, scope.PlanningContext.Body)
		if err != nil {
			return summary, err
		}
		summary.PlanningBody = string(raw)
	}
	return summary, nil
}

func (c *Compiler) decisionContinuation(ctx context.Context, scope domain.InputScope, summary *continuation) error {
	d := scope.Decision
	if d == nil || d.RunID != scope.Run.ID || d.StepID != scope.Step.ID || d.PlanRevision != scope.Run.PlanRevision || d.AttemptID != scope.Previous.ID || d.Status != "answered" || d.Answer == "" || !d.Details.Valid() {
		return domain.ErrConflict
	}
	summary.DecisionID = d.ID
	summary.Decision = &d.Details
	summary.Answer = d.Answer
	summary.ProgressRef = d.ProgressRef
	var err error
	summary.Verification, err = c.failedContinuation(ctx, scope)
	if err != nil {
		return err
	}
	return nil
}

func (c *Compiler) repairSummary(ctx context.Context, scope domain.InputScope, summary continuation) (*contextassembly.Summary, error) {
	b := scope.PreviousBatch
	if b == nil || b.ID != scope.Step.CurrentBatchID || b.Status != "finished" || b.Result.Result != domain.Fail || !b.Target.Valid() {
		return nil, domain.ErrConflict
	}
	var err error
	summary.Verification, err = c.verificationSummary(ctx, *b)
	if err != nil {
		return nil, err
	}
	summary.ProgressRef = "Correct only the confirmed failure in the original scope. Revisit omitted design conditions against the original request before editing. Do not alter checks or expand authority."
	return c.saveContinuation(ctx, summary, "progress")
}
