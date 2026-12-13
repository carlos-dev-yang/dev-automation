package kernel

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) SubmitAttempt(ctx context.Context, c domain.SubmitCommand) (domain.Receipt, error) {
	if c.CommandID == "" || c.Token == "" || c.Submission.Validate() != nil {
		return domain.Receipt{}, domain.ErrInvalidRequest
	}
	eid, err := newID()
	if err != nil {
		return domain.Receipt{}, err
	}
	did, err := newID()
	if err != nil {
		return domain.Receipt{}, err
	}
	var receipt domain.Receipt
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, c.AttemptID)
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(x.attempt.TokenHash), []byte(tokenHash(c.Token))) != 1 {
			return domain.ErrUnauthorized
		}
		existing, err := tx.FindReceipt(ctx, c.AttemptID, c.CommandID)
		if err == nil {
			if existing.PayloadHash != c.Hash() {
				return domain.ErrConflict
			}
			receipt = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if !s.canSubmit(x, c.PlanRevision, c.Generation) {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepSubmitting, domain.TransitionFacts{}); err != nil {
			return err
		}
		receipt = domain.Receipt{ID: c.CommandID, RunID: x.run.ID, AttemptID: c.AttemptID, PayloadHash: c.Hash(), Submission: c.Submission}
		if err := tx.InsertReceipt(ctx, receipt); err != nil {
			return err
		}
		if err := s.recordTool(ctx, tx, x.attempt, "mcp.submit"); err != nil {
			return err
		}
		x.attempt.TokenRevoked = true
		if err := tx.WriteAttempt(ctx, x.attempt, x.attempt.Status); err != nil {
			return err
		}
		x.step.Status = domain.StepSubmitting
		if err := tx.CASStep(ctx, x.step, x.step.Version); err != nil {
			return err
		}
		if c.Submission.Kind == "needs_decision" {
			if err := s.insertDecision(ctx, tx, domain.Decision{ID: did, RunID: x.run.ID, StepID: x.step.ID, AttemptID: x.attempt.ID, PlanRevision: x.run.PlanRevision, Details: *c.Submission.Decision, ProgressRef: c.Submission.ProgressRef, Status: "open"}); err != nil {
				return err
			}
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID(eid), RunID: x.run.ID, AttemptID: x.attempt.ID, Kind: "stop_attempt", Key: "stop:" + string(x.attempt.ID), State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "attempt.submitted", EntityID: string(x.attempt.ID), Payload: c.CommandID, CreatedAt: s.now().UTC().UnixMilli()})
	})
	if err != nil {
		return domain.Receipt{}, err
	}
	return receipt, nil
}
func (s *Service) collectedDecision(ctx context.Context, tx ports.StateTx, x executionState) error {
	decision, err := tx.DecisionForAttempt(ctx, x.attempt.ID)
	if err != nil {
		return err
	}
	if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
		return err
	}
	if decision.Status == "answered" {
		facts := domain.TransitionFacts{WaitReason: "decision", WaitResolved: true, ExecutionStopped: true, ExecutionCleanupComplete: true, PlanReady: true}
		if x.step.Status != domain.StepBlocked {
			if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepBlocked, facts); err != nil {
				return err
			}
		}
		if err := domain.CheckStepTransition(x.step.Spec.Kind, domain.StepBlocked, domain.StepReady, facts); err != nil {
			return err
		}
		x.step.Status = domain.StepReady
		x.step.NextPurpose = "decision_resume"
		if err := tx.CASStep(ctx, x.step, x.step.Version); err != nil {
			return err
		}
		return restoreWorkspace(ctx, tx, x.attempt)
	}
	return s.waitExecution(ctx, tx, x, "decision")
}
func restoreWorkspace(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	if a.WorkspaceID == "" {
		return nil
	}
	return tx.SetWorkspaceReservation(ctx, a.WorkspaceID, a.RunID, a.Generation, "held")
}
func (s *Service) AnswerDecision(ctx context.Context, id, actor string, version int64, answer string) error {
	if answer == "" {
		return domain.ErrInvalidRequest
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error { return s.answerDecision(ctx, tx, id, actor, version, answer, false) })
}

// AnswerWithinScope records an explicit owner assertion against the exact
// decision and revision. It cannot waive path protections or gate checks.
func (s *Service) AnswerWithinScope(ctx context.Context, id, actor string, version int64, answer string) error {
	if answer == "" {
		return domain.ErrInvalidRequest
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error { return s.answerDecision(ctx, tx, id, actor, version, answer, true) })
}
func (s *Service) answerDecision(ctx context.Context, tx ports.StateTx, id, actor string, version int64, answer string, confirmed bool) error {
	d, err := tx.ReadDecision(ctx, id)
	if err != nil {
		return err
	}
	x, err := readExecution(ctx, tx, d.AttemptID)
	if err != nil {
		return err
	}
	if x.run.Request.Actor != actor {
		return domain.ErrUnauthorized
	}
	if x.run.Version != version || x.run.CancelRequested || !x.current() || d.PlanRevision != x.run.PlanRevision {
		return domain.ErrConflict
	}
	if d.Status == "answered" {
		if d.Answer == answer {
			return nil
		}
		return domain.ErrConflict
	}
	if err := tx.AnswerDecision(ctx, id, answer); err != nil {
		return err
	}

	if confirmed {
		if err := tx.AppendEvent(ctx, domain.Event{RunID: d.RunID, Kind: "decision.scope_confirmed", EntityID: d.ID, Payload: "{}", CreatedAt: s.now().UnixMilli()}); err != nil {
			return err
		}
	}
	if err := tx.AppendEvent(ctx, domain.Event{RunID: d.RunID, Kind: "decision.answered", EntityID: d.ID, Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
		return err
	}
	if x.run.Status != domain.RunWaiting || x.run.WaitReason != "decision" {
		return nil
	} // Store answer; never bypass an unfinished Stop/Collect.
	if x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete {
		return domain.ErrConflict
	}
	facts := domain.TransitionFacts{WaitResolved: true, ExecutionStopped: true, ExecutionCleanupComplete: true, PlanReady: true}
	if err := domain.CheckRunTransition(x.run.Status, domain.RunActive, facts); err != nil {
		return err
	}
	if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepReady, facts); err != nil {
		return err
	}
	x.run.Status = domain.RunActive
	x.run.WaitReason = ""
	x.step.Status = domain.StepReady
	x.step.NextPurpose = "decision_resume"
	if err := tx.CASRun(ctx, x.run, x.run.Version); err != nil {
		return err
	}
	if err := tx.CASStep(ctx, x.step, x.step.Version); err != nil {
		return err
	}
	return restoreWorkspace(ctx, tx, x.attempt)
}
