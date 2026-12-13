package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

// Only local, positively attributed defects can reuse the original authority.
func quickRepairCause(b domain.EvaluationBatch) string {
	if b.SourceChanged || b.Status != "finished" || b.Result.Result != domain.Fail || b.Target.Kind != domain.TargetCommit {
		return ""
	}
	cause := b.Result.SoleCause(domain.Fail)
	if cause != "implementation" && cause != "design" {
		return ""
	}
	for _, r := range b.CheckResults {
		if r.SourceChanged || r.Advisory || r.Verdict == domain.Error || r.Verdict == domain.Inconclusive {
			return ""
		}
	}
	return cause
}

func (s *Service) queueQuickRepair(ctx context.Context, step domain.Step) (bool, error) {
	snapshot, err := s.store.ReadBatch(ctx, step.CurrentBatchID)
	if err != nil {
		return false, err
	}
	ok, err := s.repairEvidence(ctx, snapshot, step)
	if !ok || err != nil {
		return false, err
	}
	redesign, err := s.prepareRedesign(ctx, step)
	if err != nil {
		return false, err
	}
	queued := false
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, step.CurrentAttemptID)
		if err != nil {
			return err
		}
		if !localRepairAllowed(x) {
			return nil
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.step.Version != step.Version || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete || x.attempt.Dirty {
			return domain.ErrConflict
		}
		b, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return err
		}
		if b.Version != snapshot.Version {
			return domain.ErrConflict
		}
		cause := quickRepairCause(b)
		if environmentOnly(b) {
			cause = "environment"
		}
		if cause == "" {
			return nil
		}
		if err := validateRepairBatch(ctx, tx, x, b); err != nil {
			return err
		}
		reviews, err := verificationCount(ctx, tx, x.run.ID)
		if err != nil {
			return err
		}
		if reviews >= 3 {
			return nil
		}
		if cause == "design" {
			if redesign == nil {
				return nil
			}
			if err := s.activateRedesign(ctx, tx, x, b, *redesign); err != nil {
				return err
			}
			queued = true
			return s.recordRepair(ctx, tx, x, b, cause)
		}
		facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true, ReservationHeld: true}
		next := domain.StepReady
		step.NextPurpose = "repair"
		if cause == "environment" {
			next = domain.StepSubmitting
			step.NextPurpose = x.attempt.Purpose
			facts.RecheckExistingCandidate = true
		}
		if err := domain.CheckStepTransition(step.Spec.Kind, step.Status, next, facts); err != nil {
			return err
		}
		step.Status = next
		if err := tx.CASStep(ctx, step, step.Version); err != nil {
			return err
		}
		queued = true
		return s.recordRepair(ctx, tx, x, b, cause)
	})
	return queued, err
}
func validateRepairBatch(ctx context.Context, tx ports.StateTx, x executionState, b domain.EvaluationBatch) error {
	plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
	if err != nil {
		return err
	}
	c, err := tx.ReadCandidate(ctx, x.step.ID)
	if err != nil {
		return err
	}
	if plan.Plan.Workflow != "quick-code" || !x.step.Spec.Mutable || (x.step.Status != domain.StepRejected && (x.step.Status != domain.StepErrored || !environmentOnly(b))) || b.RunID != x.run.ID || b.StepID != x.step.ID || b.PlanRevision != x.run.PlanRevision || b.Generation != x.attempt.Generation || b.ContractHash != plan.Plan.ContractHash || c.AttemptID != x.attempt.ID || !c.Target.Equal(b.Target) {
		return domain.ErrConflict
	}
	if err := batchQuiescent(ctx, tx, b); err != nil {
		return err
	}
	return checkLease(ctx, tx, x.attempt)
}

func repairInput(ctx context.Context, tx ports.StateTx, scope *domain.InputScope) error {
	a, err := tx.ReadAttempt(ctx, scope.Step.CurrentAttemptID)
	if err != nil {
		return err
	}
	b, err := tx.ReadBatch(ctx, scope.Step.CurrentBatchID)
	if err != nil {
		return err
	}
	if a.Status != domain.AttemptExited || !a.CleanupComplete || b.RunID != scope.Run.ID || b.StepID != scope.Step.ID || b.Generation != scope.Generation || b.PlanRevision != scope.Run.PlanRevision || b.ContractHash != scope.Plan.ContractHash || quickRepairCause(b) != "implementation" {
		return domain.ErrConflict
	}
	scope.Previous = &a
	scope.PreviousBatch = &b
	return nil
}

// A transient evaluator environment error can only recheck the same committed
// candidate. Never issue a writer, retry mixed failures or reuse old verdicts.
func environmentOnly(b domain.EvaluationBatch) bool {
	if b.SourceChanged || b.Status != "finished" || b.Result.Result != domain.Inconclusive || b.Target.Kind != domain.TargetCommit {
		return false
	}
	return b.Result.SoleCause(domain.Inconclusive) == "environment"
}
func verificationCount(ctx context.Context, tx ports.StateTx, id domain.RunID) (int, error) {
	count := 0
	var cursor int64
	for {
		page, err := tx.RunEventPage(ctx, id, cursor)
		if err != nil {
			return 0, err
		}
		for _, e := range page.Events {
			if e.Kind == "verification.finished" {
				count++
			}
		}
		if !page.HasMore {
			return count, nil
		}
		cursor = page.NextSequence
	}
}

// Reassess only the rejected unit. This records the remaining allocation;
// normal Claim and evaluator fan-out still reserve against every funding account.
func (s *Service) recordRepair(ctx context.Context, tx ports.StateTx, x executionState, b domain.EvaluationBatch, cause string) error {
	calls, err := tx.ReadBudget(ctx, x.run.ID)
	if err != nil {
		return err
	}
	timed, err := tx.ReadModelTimeBudget(ctx, x.run.ID)
	if err != nil {
		return err
	}
	scope := domain.AssessScope(x.run.Request.Text, x.run.Request.Routing.Assessment.Paths)
	if pinned := x.run.Request.Routing.Scope; x.run.Request.Chat != nil && pinned != nil {
		scope = *pinned
	}
	if cause == "design" {
		scope.Uncertainty = "high"
		scope.Design = "revisit"
	}
	if cause == "environment" {
		scope.Verification = "recheck"
	}
	raw, err := domain.EncodeStrict(struct {
		Scope domain.ScopeReview `json:"scope"`
		Calls domain.Budget      `json:"calls"`
		Time  domain.Budget      `json:"model_time"`
	}{scope, calls, timed})
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "repair." + cause, EntityID: b.ID, Payload: string(raw), CreatedAt: s.now().UnixMilli()})
}

func localRepairAllowed(x executionState) bool {
	r := x.run.Request.Routing
	return r != nil && r.RiskReviewed && r.Assessment.SingleSlice && r.Assessment.RequirementsClear && len(r.Assessment.Paths) > 0 && len(r.Assessment.RiskFlags) == 0 && x.run.Improvement == nil && x.run.Request.Goal == domain.GoalValidated
}

// Read artifacts outside the transaction. Queue only against the same version.
func (s *Service) repairEvidence(ctx context.Context, b domain.EvaluationBatch, step domain.Step) (bool, error) {
	if quickRepairCause(b) == "" && !environmentOnly(b) {
		return false, nil
	}
	if _, complete := b.CheckOutcome(); !complete || !batchMatchesStep(b, step) || !boundChecks(b) {
		return false, nil
	}
	observed, err := s.verificationOutcome(ctx, b, false)
	if errors.Is(err, domain.ErrEvidenceUnavailable) || errors.Is(err, domain.ErrConflict) {
		return false, nil
	}
	return observed.Result == b.Result.Result && reflect.DeepEqual(observed.Issues, b.Result.Issues), err
}

// The queue and the writer claim can straddle a restart. Re-open the
// actual failure evidence before preparing input for the next attempt.
func (s *Service) verifyRepairInput(ctx context.Context, scope domain.InputScope) error {
	b := scope.DesignFailure
	step := scope.Step
	if scope.Purpose == "repair" {
		b = scope.PreviousBatch
	}
	if b == nil {
		return nil
	}
	if scope.DesignFailure != nil {
		// loadDesignFailure already compared these to the prior step.
		step.Spec.Requirements = b.Requirements
	}
	ok, err := s.repairEvidence(ctx, *b, step)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
