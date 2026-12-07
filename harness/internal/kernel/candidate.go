package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// CaptureCandidate accepts a trusted workspace observation, never a worker's PASS assertion.
func (s *Service) CaptureCandidate(ctx context.Context, id domain.AttemptID, o domain.CandidateObservation) error {
	incomplete := o.Dirty || !o.Report.Valid()
	if !incomplete {
		if err := s.verifyCandidateObservation(ctx, o); err != nil {
			return err
		}
	}
	decisionID, err := newID()
	if err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, id)
		if err != nil {
			return err
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.step.Status != domain.StepSubmitting || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := recheckProgress(ctx, tx, x, o.Progress); err != nil {
			return err
		}
		if !o.OwnershipKnown {
			return s.submissionDecision(ctx, tx, x, decisionID, "작업 결과의 소유/허용 범위를 확인해 주세요.")
		}
		if incomplete {
			return s.finalizeSubmission(ctx, tx, x, decisionID)
		}
		if o.Target.Kind == domain.TargetCommit && o.Target.Commit.RepoID != x.run.Request.RepoID {
			return domain.ErrUnauthorized
		}
		for _, ref := range []domain.ArtifactRef{o.Manifest, o.Report} {
			if err := tx.PutArtifact(ctx, ref); err != nil {
				return err
			}
		}
		if o.Target.Kind == domain.TargetArtifact {
			if err := tx.PutArtifact(ctx, o.Body); err != nil {
				return err
			}
		}
		return tx.PutCandidate(ctx, domain.Candidate{StepID: x.step.ID, AttemptID: id, PlanRevision: x.run.PlanRevision, Generation: x.attempt.Generation, Target: o.Target, Manifest: o.Manifest, Report: o.Report})
	})
}
func (s *Service) verifyEvidence(ctx context.Context, refs ...domain.ArtifactRef) error {
	if s.evidence == nil {
		return domain.ErrEvidenceUnavailable
	}
	for _, ref := range refs {
		if err := s.evidence.Verify(ctx, ref); err != nil {
			return errors.Join(domain.ErrEvidenceUnavailable, err)
		}
	}
	return nil
}
func (s *Service) finalizeSubmission(ctx context.Context, tx ports.StateTx, x executionState, decisionID string) error {
	if x.step.FinalizationsAllocated >= 1 {
		return s.submissionDecision(ctx, tx, x, decisionID, "마무리 시도 후에도 제출이 미완료입니다. 남은 결과와 추가 작업 범위를 결정해 주세요.")
	}
	// Capacity is checked and its resumable wait recorded by the common Claim path.
	facts := domain.TransitionFacts{FinalizationEligible: true, FinalizationsAllocated: x.step.FinalizationsAllocated, ExecutionStopped: true, ExecutionCleanupComplete: true, ReservationHeld: true}
	if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepReady, facts); err != nil {
		return err
	}
	x.step.Status = domain.StepReady
	x.step.NextPurpose = "submission_finalize"
	return tx.CASStep(ctx, x.step, x.step.Version)
}
func (s *Service) submissionDecision(ctx context.Context, tx ports.StateTx, x executionState, id, question string) error {
	if err := tx.InsertDecision(ctx, domain.Decision{ID: id, RunID: x.run.ID, StepID: x.step.ID, AttemptID: x.attempt.ID, PlanRevision: x.run.PlanRevision, Details: domain.DecisionDetails{Question: question, Options: []string{}, Impact: "Execution remains paused and existing work is retained pending this decision."}, ProgressRef: "attempt:" + string(x.attempt.ID), Status: "open"}); err != nil {
		return err
	}
	if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
		return err
	}
	return s.waitExecution(ctx, tx, x, "decision")
}

func (s *Service) verifyCandidateEvidence(ctx context.Context, c domain.Candidate) error {
	if err := s.verifyEvidence(ctx, c.Manifest, c.Report); err != nil {
		return err
	}
	if c.Target.Kind != domain.TargetArtifact {
		return nil
	}
	var ref domain.ArtifactRef
	if err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		ref, err = tx.ReadArtifact(ctx, c.Target.Artifact.ID)
		return err
	}); err != nil {
		return err
	}
	if ref.Hash != c.Target.Artifact.ContentHash {
		return domain.ErrEvidenceUnavailable
	}
	return s.verifyEvidence(ctx, ref)
}

func (s *Service) verifyCandidateObservation(ctx context.Context, o domain.CandidateObservation) error {
	if !o.Target.Valid() || !o.Manifest.Valid() {
		return domain.ErrInvalidRequest
	}
	if o.Target.Kind == domain.TargetArtifact {
		if !o.Body.Valid() || o.Target.Artifact.ID != o.Body.ID || o.Target.Artifact.ContentHash != o.Body.Hash {
			return domain.ErrInvalidRequest
		}
		if err := s.verifyEvidence(ctx, o.Body); err != nil {
			return err
		}
	}
	if err := s.verifyEvidence(ctx, o.Manifest, o.Report); err != nil {
		return err
	}
	return nil
}
