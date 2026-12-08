package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// recordObservedSubmission runs in the collection transaction. An earlier
// authenticated submission receipt is authoritative; a final CLI report cannot
// replace it. This trusted collector path never grants a model user authority.
func (s *Service) recordObservedSubmission(ctx context.Context, tx ports.StateTx, x executionState, observed *domain.Submission) error {
	if observed == nil || x.attempt.BatchID != "" {
		return nil
	}
	_, err := tx.SubmissionForAttempt(ctx, x.attempt.ID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	command := domain.SubmitCommand{CommandID: "observed:" + string(x.attempt.ID), AttemptID: x.attempt.ID, PlanRevision: x.attempt.PlanRevision, Generation: x.attempt.Generation, Submission: *observed}
	receipt := domain.Receipt{ID: command.CommandID, RunID: x.run.ID, AttemptID: x.attempt.ID, PayloadHash: command.Hash(), Submission: *observed}
	if err := tx.InsertReceipt(ctx, receipt); err != nil {
		return err
	}
	if observed.Kind == "needs_decision" {
		return s.insertDecision(ctx, tx, domain.Decision{ID: "decision:" + string(x.attempt.ID), RunID: x.run.ID, StepID: x.step.ID, AttemptID: x.attempt.ID, PlanRevision: x.run.PlanRevision, Details: *observed.Decision, ProgressRef: observed.ProgressRef, Status: "open"})
	}
	return nil
}
