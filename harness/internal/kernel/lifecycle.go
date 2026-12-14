package kernel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type executionState struct {
	attempt domain.Attempt
	step    domain.Step
	run     domain.Run
}

func readExecution(ctx context.Context, tx ports.StateTx, id domain.AttemptID) (executionState, error) {
	var state executionState
	var err error
	state.attempt, err = tx.ReadAttempt(ctx, id)
	if err != nil {
		return state, err
	}
	state.step, err = tx.ReadStep(ctx, state.attempt.StepID)
	if err != nil {
		return state, err
	}
	state.run, err = tx.ReadRun(ctx, state.attempt.RunID)
	return state, err
}
func (x executionState) current() bool {
	if x.run.PlanRevision != x.attempt.PlanRevision {
		return false
	}
	if x.attempt.BatchID != "" {
		return x.step.CurrentBatchID == x.attempt.BatchID
	}
	return x.step.CurrentAttemptID == x.attempt.ID
}
func (s *Service) BeginStart(ctx context.Context, id domain.EffectID) (domain.Claim, error) {
	return s.beginStart(ctx, id, nil)
}
func (s *Service) beginStart(ctx context.Context, id domain.EffectID, supported func(string) bool) (domain.Claim, error) {
	token, err := newID()
	if err != nil {
		return domain.Claim{}, err
	}
	var claim domain.Claim
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		effect, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if effect.Kind != "start_attempt" || effect.State != "pending" {
			return domain.ErrConflict
		}
		x, err := readExecution(ctx, tx, effect.AttemptID)
		if err != nil {
			return err
		}
		if err := s.chatAllowed(ctx, tx, x.run.Request.ProjectID, x.run.Request.Chat); err != nil {
			return err
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.attempt.Status != domain.AttemptAllocated {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := domain.CheckAttemptTransition(x.attempt.Status, domain.AttemptStarting, domain.ExecutionFacts{}); err != nil {
			return err
		}
		x.attempt.Status = domain.AttemptStarting
		x.attempt.TokenHash = tokenHash(token)
		if err := tx.WriteAttempt(ctx, x.attempt, domain.AttemptAllocated); err != nil {
			return err
		}
		if err := tx.SetEffectState(ctx, id, "pending", "executing"); err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
		if err != nil {
			return err
		}
		if supported != nil && !supported(plan.Plan.Workflow) {
			return domain.ErrUnsupported
		}
		claim = domain.Claim{Attempt: x.attempt, Token: token, Step: x.step, Plan: plan.Plan}
		return nil
	})
	if err != nil {
		return domain.Claim{}, err
	}
	return claim, nil
}
func checkLease(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	if a.WorkspaceID == "" {
		return nil
	}
	w, err := tx.ReadWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	if w.OwnerRunID != a.RunID || w.Generation != a.Generation || w.Reservation != "held" || w.Lifecycle != "active" {
		return domain.ErrConflict
	}
	return nil
}
func (s *Service) RecordStart(ctx context.Context, id domain.EffectID, observation domain.StartObservation) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		effect, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if effect.State != "executing" || effect.Kind != "start_attempt" {
			return domain.ErrConflict
		}
		x, err := readExecution(ctx, tx, effect.AttemptID)
		if err != nil {
			return err
		}
		if x.attempt.Status != domain.AttemptStarting {
			return domain.ErrConflict
		}
		state, effectState, err := startOutcome(observation)
		if err != nil {
			return err
		}
		x.attempt.Status = state
		x.attempt.Handle = observation.Handle
		x.attempt.StartOutcome = observation.Outcome
		if err := recordRuntimeOutcome(ctx, tx, x.attempt.ID, observation.Outcome); err != nil {
			return err
		}
		if state == domain.AttemptRunning {
			if err := s.callEvent(ctx, tx, x.attempt, "call.started", ""); err != nil {
				return err
			}
		}
		if state != domain.AttemptRunning {
			x.attempt.TokenRevoked = true
		}
		if err := tx.WriteAttempt(ctx, x.attempt, domain.AttemptStarting); err != nil {
			return err
		}
		if err := tx.SetEffectState(ctx, id, "executing", effectState); err != nil {
			return err
		}
		if state == domain.AttemptUnknown {
			if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
				return err
			}
			if !x.run.CancelRequested && x.current() {
				return s.waitExecution(ctx, tx, x, "process_unknown")
			}
		}
		return nil
	})
}
func startOutcome(o domain.StartObservation) (domain.AttemptStatus, string, error) {
	switch o.Outcome {
	case "started":
		if o.Handle.Adapter == "" || o.Handle.StartIdentity == "" {
			return "", "", domain.ErrInvalidRequest
		}
		return domain.AttemptRunning, "succeeded", nil
	case "not_started":
		return domain.AttemptCollecting, "failed", nil
	case "unknown":
		return domain.AttemptUnknown, "unknown", nil
	default:
		return "", "", domain.ErrInvalidRequest
	}
}
func blockWorkspace(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	if a.WorkspaceID == "" {
		return nil
	}
	return tx.SetWorkspaceReservation(ctx, a.WorkspaceID, a.RunID, a.Generation, "blocked")
}
func (s *Service) waitExecution(ctx context.Context, tx ports.StateTx, x executionState, reason string) error {
	changed := x.run.Status != domain.RunWaiting || x.run.WaitReason != reason
	if x.run.Status != domain.RunWaiting {
		if err := domain.CheckRunTransition(x.run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: reason}); err != nil {
			return err
		}
	}
	x.run.Status = domain.RunWaiting
	x.run.WaitReason = reason
	if err := tx.CASRun(ctx, x.run, x.run.Version); err != nil {
		return err
	}
	if x.step.Status != domain.StepBlocked {
		if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepBlocked, domain.TransitionFacts{WaitReason: reason}); err != nil {
			return err
		}
	}
	x.step.Status = domain.StepBlocked
	if err := tx.CASStep(ctx, x.step, x.step.Version); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "run.waiting", EntityID: string(x.attempt.ID), Payload: reason, CreatedAt: s.now().UTC().UnixMilli()})
}
func (s *Service) RecordStopped(ctx context.Context, id domain.AttemptID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		a, err := tx.ReadAttempt(ctx, id)
		if err != nil {
			return err
		}
		if a.Status == domain.AttemptCollecting {
			return nil
		}
		if err := domain.CheckAttemptTransition(a.Status, domain.AttemptCollecting, domain.ExecutionFacts{Stopped: true}); err != nil {
			return err
		}
		if err := s.callEvent(ctx, tx, a, "call.stopped", ""); err != nil {
			return err
		}
		previous := a.Status
		a.Status = domain.AttemptCollecting
		a.TokenRevoked = true
		return tx.WriteAttempt(ctx, a, previous)
	})
}
func (s *Service) RecordCollected(ctx context.Context, id domain.AttemptID, result domain.CollectedResult) error {
	if err := s.validateCollectedUsage(ctx, result); err != nil {
		return err
	}
	if result.ObservedSubmission != nil && (result.ObservedSubmission.Validate() != nil || result.ObservedSubmission.ReportRef != result.OutputRef) {
		return domain.ErrInvalidRequest
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, id)
		if err != nil {
			return err
		}
		if x.attempt.Status == domain.AttemptExited && x.attempt.OutputRef == result.OutputRef {
			if x.attempt.Usage != result.Usage || x.attempt.TranscriptRef != result.TranscriptRef || x.attempt.RawOutputRef != result.RawOutputRef {
				return domain.ErrConflict
			}
			return nil
		}
		if x.attempt.Status != domain.AttemptCollecting {
			return domain.ErrConflict
		}
		if !result.CleanupComplete {
			if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
				return err
			}
			if x.run.CancelRequested {
				x.run.WaitReason = "cleanup_required"
				return tx.CASRun(ctx, x.run, x.run.Version)
			}
			return s.waitExecution(ctx, tx, x, "cleanup_required")
		}
		if result.OutputRef == "" {
			return domain.ErrEvidenceUnavailable
		}
		if err := domain.CheckAttemptTransition(x.attempt.Status, domain.AttemptExited, domain.ExecutionFacts{Stopped: true, Collected: true, CleanupComplete: true}); err != nil {
			return err
		}
		x.attempt.Status = domain.AttemptExited
		x.attempt.CleanupComplete = true
		x.attempt.OutputRef = result.OutputRef
		x.attempt.RawOutputRef = result.RawOutputRef
		x.attempt.TranscriptRef = result.TranscriptRef
		x.attempt.Dirty = result.Dirty
		x.attempt.ExitCode = result.ExitCode
		x.attempt.Usage = result.Usage
		if err := tx.WriteAttempt(ctx, x.attempt, domain.AttemptCollecting); err != nil {
			return err
		}
		if err := s.callEvent(ctx, tx, x.attempt, "call.recorded", ""); err != nil {
			return err
		}
		if err := settleCalls(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := settleModelTime(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := s.callEvent(ctx, tx, x.attempt, "call.aggregated", ""); err != nil {
			return err
		}
		return s.acceptCollectedReport(ctx, tx, x, result)

	})
}
func (s *Service) implicitSubmission(ctx context.Context, tx ports.StateTx, x executionState) error {
	if x.step.Status != domain.StepRunning {
		return nil
	}
	if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepSubmitting, domain.TransitionFacts{}); err != nil {
		return err
	}
	x.step.Status = domain.StepSubmitting
	return tx.CASStep(ctx, x.step, x.step.Version)
}

func (s *Service) resumeCollection(ctx context.Context, tx ports.StateTx, x *executionState) error {
	if x.run.Status != domain.RunWaiting || (x.run.WaitReason != "cleanup_required" && x.run.WaitReason != "process_unknown" && x.run.WaitReason != "evidence_unavailable") {
		return nil
	}
	facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true, CollectionRecovered: true}
	if err := domain.CheckRunTransition(x.run.Status, domain.RunActive, facts); err != nil {
		return err
	}
	next := domain.StepSubmitting
	if x.attempt.BatchID != "" {
		b, err := tx.ReadBatch(ctx, x.attempt.BatchID)
		if err != nil {
			return err
		}
		for _, member := range b.Members {
			a, err := tx.ReadAttempt(ctx, member.AttemptID)
			if err != nil {
				return err
			}
			if a.Status == domain.AttemptUnknown || a.Status == domain.AttemptCollecting {
				return nil
			}
		}
		next = domain.StepVerifying
		facts = verificationFacts(x.attempt.WorkspaceID != "")
	}
	if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, next, facts); err != nil {
		return err
	}
	x.run.Status = domain.RunActive
	x.run.WaitReason = ""
	x.step.Status = next
	if err := tx.CASRun(ctx, x.run, x.run.Version); err != nil {
		return err
	}
	x.run.Version++
	if err := tx.CASStep(ctx, x.step, x.step.Version); err != nil {
		return err
	}
	x.step.Version++
	return nil
}

func (s *Service) advanceCollected(ctx context.Context, tx ports.StateTx, x executionState, observed *domain.Submission) error {
	if !x.current() || x.run.CancelRequested {
		return nil
	}
	if err := s.resumeCollection(ctx, tx, &x); err != nil {
		return err
	}
	if x.run.Status != domain.RunActive {
		return nil
	}
	if err := restoreWorkspace(ctx, tx, x.attempt); err != nil {
		return err
	}
	if x.attempt.BatchID != "" {
		return nil
	}
	if err := s.recordObservedSubmission(ctx, tx, x, observed); err != nil {
		return err
	}
	receipt, err := tx.SubmissionForAttempt(ctx, x.attempt.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return s.implicitSubmission(ctx, tx, x)
	}
	if err != nil {
		return err
	}
	if receipt.Submission.Kind == "needs_decision" {
		return s.collectedDecision(ctx, tx, x)
	}
	return s.implicitSubmission(ctx, tx, x) // Candidate capture/verification is a separate durable next action.
}

func (s *Service) acceptCollectedReport(ctx context.Context, tx ports.StateTx, x executionState, result domain.CollectedResult) error {
	if slices.Contains(x.step.Spec.ManagedRoles, x.attempt.Role) {
		ok, err := managedReceipt(ctx, tx, x.attempt)
		if err != nil {
			return err
		}
		if !ok {
			if !x.current() || x.run.CancelRequested {
				return nil
			}
			if err := restoreWorkspace(ctx, tx, x.attempt); err != nil {
				return err
			}
			return s.missingProof(ctx, tx, x)
		}
		result.ObservedSubmission = nil
	}
	if x.attempt.BatchID != "" {
		if err := attachCollectedEvaluation(ctx, tx, x.attempt); err != nil {
			return err
		}
	}
	if err := s.advanceCollected(ctx, tx, x, result.ObservedSubmission); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "attempt.collected", EntityID: string(x.attempt.ID), Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()})
}
