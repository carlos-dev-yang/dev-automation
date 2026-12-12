package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"strings"
)

// Only local, positively attributed defects can reuse the original authority.
func quickRepairCause(b domain.EvaluationBatch) string {
	if b.SourceChanged || b.Status != "finished" || b.Result.Result != domain.Fail || b.Target.Kind != domain.TargetCommit {
		return ""
	}
	cause := ""
	for _, reason := range b.Result.Reasons {
		switch {
		case strings.HasPrefix(reason, "check: "), strings.HasPrefix(reason, "implementation: "):
			if cause == "" {
				cause = "implementation"
			}
		case strings.HasPrefix(reason, "design: "):
			cause = "design"
		case strings.HasPrefix(reason, "critical finding: "), strings.HasPrefix(reason, "reported FAIL: "):
		default:
			return ""
		}
	}
	return cause
}

func (s *Service) queueQuickRepair(ctx context.Context, step domain.Step) (bool, error) {
	queued := false
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, step.CurrentAttemptID)
		if err != nil {
			return err
		}
		r := x.run.Request.Routing
		if r == nil || !r.RiskReviewed || !r.Assessment.SingleSlice || !r.Assessment.RequirementsClear || len(r.Assessment.Paths) == 0 || len(r.Assessment.RiskFlags) != 0 || x.run.Improvement != nil || x.run.Request.Goal != domain.GoalValidated {
			return nil
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.step.Version != step.Version || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete || x.attempt.Dirty {
			return domain.ErrConflict
		}
		b, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return err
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
	if a.Status != domain.AttemptExited || !a.CleanupComplete || b.RunID != scope.Run.ID || b.StepID != scope.Step.ID || b.Generation != scope.Generation || b.PlanRevision != scope.Run.PlanRevision || b.ContractHash != scope.Plan.ContractHash || quickRepairCause(b) == "" {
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
	found := false
	for _, reason := range b.Result.Reasons {
		if strings.HasPrefix(reason, "environment: ") {
			found = true
			continue
		}
		if !strings.HasPrefix(reason, "reported INCONCLUSIVE: ") {
			return false
		}
	}
	return found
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
