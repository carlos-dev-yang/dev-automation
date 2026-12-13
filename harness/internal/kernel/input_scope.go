package kernel

import (
	"context"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
	"time"
)

func WithExecutionInputs(provider ports.ExecutionInputProvider) Option {
	return func(s *Service) { s.inputs = provider }
}
func inputScope(ctx context.Context, tx ports.StateTx, step domain.Step, role, purpose string) (domain.InputScope, error) {
	scope := domain.InputScope{Step: step, Role: role, Purpose: purpose}
	var err error
	scope.Run, err = tx.ReadRun(ctx, step.RunID)
	if err != nil {
		return scope, err
	}
	if scope.Run.CancelRequested || scope.Run.Status != domain.RunActive || scope.Run.PlanRevision != step.PlanRevision {
		return scope, domain.ErrConflict
	}
	plan, err := tx.ReadPlan(ctx, step.RunID, step.PlanRevision)
	if err != nil {
		return scope, err
	}
	scope.Corrections, err = corrections(ctx, tx, step.RunID)
	if err != nil {
		return scope, err
	}
	scope.Plan = plan.Plan
	if err := loadDesignFailure(ctx, tx, &scope); err != nil {
		return scope, err
	}
	scope.Progress, err = acceptedProgress(ctx, tx, step, scope.Plan)
	if err != nil {
		return scope, err
	}
	if step.Spec.WorkspaceID != "" {
		scope.Workspace, err = tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
		if err != nil {
			return scope, err
		}
		w := scope.Workspace
		if w.ProjectID != scope.Run.Request.ProjectID || w.RepoID != scope.Run.Request.RepoID || (step.Spec.Mutable && w.Mode != "run_worktree") || (w.Mode == "run_worktree" && w.CreatedForRunID != scope.Run.ID) {
			return scope, domain.ErrUnauthorized
		}
		if w.Lifecycle != "active" || (w.Reservation != "free" && (w.Reservation != "held" || w.OwnerRunID != scope.Run.ID)) {
			return scope, domain.ErrConflict
		}
		if w.Mode == "stable_view" {
			resource, err := executionSource(ctx, tx, scope.Run, w, scope.Plan)
			if err != nil {
				return scope, err
			}
			source := viewSource(resource)
			scope.Source = &source
		} else if scope.Plan.Source != nil {
			return scope, domain.ErrConflict
		}
		scope.Generation = w.Generation
		if w.Reservation == "free" {
			scope.Generation++
		}
	}
	scope.PlanningContext, err = planningContext(ctx, tx, scope)
	if err != nil {
		return scope, err
	}
	if err := readContinuation(ctx, tx, &scope); err != nil {
		return scope, err
	}

	return scope, nil
}
func claimInputScope(ctx context.Context, tx ports.StateTx, id domain.StepID) (domain.InputScope, error) {
	step, err := tx.ReadStep(ctx, id)
	if err != nil {
		return domain.InputScope{}, err
	}
	if step.Status != domain.StepReady {
		return domain.InputScope{}, domain.ErrConflict
	}
	if step.Spec.Kind == domain.StepGate {
		return domain.InputScope{}, domain.ErrUnsupported
	}
	scope, err := inputScope(ctx, tx, step, step.Spec.Role, step.NextPurpose)
	if err != nil {
		return scope, err
	}
	if step.Spec.Mutable {
		if err := reviewCorrectionRisk(scope); err != nil {
			return scope, err
		}
		if err := requireSkillReviewAcknowledged(ctx, tx, scope.Run); err != nil {
			return domain.InputScope{}, err
		}
	}
	return scope, nil
}
func evaluatorInputScope(ctx context.Context, tx ports.StateTx, id, role string) (domain.InputScope, error) {
	batch, step, err := activeBatch(ctx, tx, id)
	if err != nil {
		return domain.InputScope{}, err
	}
	result, complete := batch.CheckOutcome()
	if batch.Status != "checks" || !complete || result.Result != domain.Pass || !slices.Contains(batch.Roles, role) {
		return domain.InputScope{}, domain.ErrConflict
	}
	scope, err := inputScope(ctx, tx, step, role, "evaluate")
	if err != nil {
		return scope, err
	}
	if !scope.PlanningContext.Equal(batch.PlanningContext) {
		return scope, domain.ErrConflict
	}
	scope.Batch = &batch
	candidate, err := tx.ReadCandidate(ctx, step.ID)
	if err != nil {
		return scope, err
	}
	if candidate.PlanRevision != batch.PlanRevision || candidate.Generation != batch.Generation || !candidate.Target.Equal(batch.Target) {
		return scope, domain.ErrConflict
	}
	if err := evaluatorCandidateSource(ctx, tx, step, candidate); err != nil {
		return scope, err
	}
	if candidate.Target.Kind == domain.TargetArtifact {
		body, err := tx.ReadArtifact(ctx, candidate.Target.Artifact.ID)
		if err != nil {
			return scope, err
		}
		if body.Hash != candidate.Target.Artifact.ContentHash {
			return scope, domain.ErrEvidenceUnavailable
		}
		scope.TargetBody = &body
	}
	scope.Candidate = &candidate
	return scope, nil
}
func (s *Service) prepareClaimInput(ctx context.Context, id domain.StepID) (domain.InputScope, domain.ReadyInput, error) {
	var scope domain.InputScope
	if s.inputs == nil {
		return scope, domain.ReadyInput{}, domain.ErrUnsupported
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error { var err error; scope, err = claimInputScope(ctx, tx, id); return err })
	if err != nil {
		return scope, domain.ReadyInput{}, err
	}
	if err := s.verifyRepairInput(ctx, scope); err != nil {
		return scope, domain.ReadyInput{}, err
	}
	ref, err := s.prepareScopedInput(ctx, scope)
	return scope, ref, err
}
func (s *Service) prepareEvaluatorInputs(ctx context.Context, batch domain.EvaluationBatch) ([]domain.InputScope, []domain.ReadyInput, error) {
	if s.inputs == nil {
		return nil, nil, domain.ErrUnsupported
	}
	scopes := make([]domain.InputScope, len(batch.Roles))
	refs := make([]domain.ReadyInput, len(batch.Roles))
	for i, role := range batch.Roles {
		err := s.store.Transact(ctx, func(tx ports.StateTx) error {
			var err error
			scopes[i], err = evaluatorInputScope(ctx, tx, batch.ID, role)
			return err
		})
		if err != nil {
			return nil, nil, err
		}
		refs[i], err = s.prepareScopedInput(ctx, scopes[i])
		if err != nil {
			return nil, nil, err
		}
	}
	return scopes, refs, nil
}
func (s *Service) prepareScopedInput(ctx context.Context, scope domain.InputScope) (domain.ReadyInput, error) {
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if scope.TargetBody != nil {
		if err := s.verifyEvidence(bounded, *scope.TargetBody); err != nil {
			return domain.ReadyInput{}, err
		}
	}
	if scope.PlanningContext != nil {
		if err := s.verifyCandidateEvidence(bounded, scope.PlanningContext.Candidate); err != nil {
			return domain.ReadyInput{}, err
		}
	}
	if scope.Progress != nil {
		if err := s.verifyCandidateEvidence(bounded, *scope.Progress); err != nil {
			return domain.ReadyInput{}, err
		}
	}
	ref, err := s.inputs.Prepare(bounded, scope)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	if !ref.Valid() {
		return domain.ReadyInput{}, domain.ErrEvidenceUnavailable
	}
	return ref, nil
}

func readContinuation(ctx context.Context, tx ports.StateTx, scope *domain.InputScope) error {
	if scope.Purpose == "repair" {
		return repairInput(ctx, tx, scope)
	}
	if scope.Purpose == "decision_resume" || scope.Purpose == "submission_finalize" {
		previous, err := tx.ReadAttempt(ctx, scope.Step.CurrentAttemptID)
		if err != nil {
			return err
		}
		if previous.Status != domain.AttemptExited || !previous.CleanupComplete {
			return domain.ErrConflict
		}
		scope.Previous = &previous
		if scope.Purpose == "submission_finalize" {
			receipt, err := tx.SubmissionForAttempt(ctx, previous.ID)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if err == nil {
				scope.Receipt = &receipt
			}
		}
	}
	if scope.Purpose == "decision_resume" {
		decision, err := tx.DecisionForAttempt(ctx, scope.Step.CurrentAttemptID)
		if err != nil {
			return err
		}
		if decision.Status != "answered" {
			return domain.ErrConflict
		}
		scope.Decision = &decision
		if decision.VerificationBatchID != "" {
			if decision.VerificationBatchID != scope.Step.CurrentBatchID {
				return domain.ErrConflict
			}
			b, err := tx.ReadBatch(ctx, scope.Step.CurrentBatchID)
			if err != nil {
				return err
			}
			if b.RunID != scope.Run.ID || b.StepID != scope.Step.ID || b.PlanRevision != scope.Run.PlanRevision || b.Status != "finished" || b.Result.Result == domain.Pass {
				return domain.ErrConflict
			}
			scope.PreviousBatch = &b
		}
	}
	return nil
}

// Corrections can raise the verification floor, but cannot authorize new
// checks or spend. The normal Claim reservations remain mandatory.
func reviewCorrectionRisk(scope domain.InputScope) error {
	var paths []string
	if routing := scope.Run.Request.Routing; routing != nil {
		paths = routing.Assessment.Paths
	}
	for _, correction := range scope.Corrections {
		if correction.ScopeConfirmed && !scope.Run.Request.DeepReview(paths) {
			continue
		}
		if !coversHighRisk(scope.Plan) {
			return errCorrectionRisk
		}
	}
	return nil
}
func coversHighRisk(plan domain.Plan) bool {
	if len(plan.Steps) == 0 {
		return false
	}
	gate := plan.Steps[len(plan.Steps)-1]
	if !slices.Contains(gate.Requirements, domain.FalseSuccess) || !slices.Contains(gate.Requirements, domain.IntentReview) {
		return false
	}
	for _, id := range domain.BehaviorChecks() {
		if !slices.ContainsFunc(gate.Checks, func(c domain.CheckSpec) bool { return c.ID == id && c.Required }) {
			return false
		}
	}
	return true
}

var errCorrectionRisk = fmt.Errorf("%w: correction requires risk review", domain.ErrUnsupported)
