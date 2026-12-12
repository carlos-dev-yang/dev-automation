package kernel

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// AcceptInquiry applies the answer-artifact completion predicate. It does not
// assert code quality or invent an A/B review for a read-only explanation.
func (s *Service) AcceptInquiry(ctx context.Context, id domain.StepID) error {
	candidate, err := s.store.ReadCandidate(ctx, id)
	if err != nil {
		return err
	}
	if err := s.verifyInquiryArtifact(ctx, candidate); err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, candidate.AttemptID)
		if err != nil {
			return err
		}
		current, err := tx.ReadCandidate(ctx, id)
		if err != nil {
			return err
		}
		if invalidInquiry(x, current, candidate) {
			return domain.ErrConflict
		}
		plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
		if err != nil {
			return err
		}
		if plan.Plan.Workflow != "inquiry" {
			return domain.ErrUnsupported
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		if x.step.Status == domain.StepAccepted {
			return nil
		}
		if x.step.Spec.ManagedProof {
			proof, err := readManagedProof(ctx, tx, x.attempt)
			if err != nil {
				return err
			}
			if !proof.complete() {
				return s.waitExecution(ctx, tx, x, "evidence_unavailable")
			}
		}
		facts := verificationFacts(x.attempt.WorkspaceID != "")
		if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepVerifying, facts); err != nil {
			return err
		}
		if err := domain.CheckStepTransition(x.step.Spec.Kind, domain.StepVerifying, domain.StepAccepted, facts); err != nil {
			return err
		}
		batch := domain.EvaluationBatch{ID: "answer:" + string(x.attempt.ID), RunID: x.run.ID, StepID: id, PlanRevision: x.run.PlanRevision, Generation: x.attempt.Generation, Version: 1, Status: "finished", Target: candidate.Target, ContractHash: plan.Plan.ContractHash, Roles: []string{}, Requirements: x.step.Spec.Requirements, Checks: []domain.CheckSpec{}, CheckResults: []domain.CheckResult{}, Members: []domain.EvaluationMember{}, Result: domain.EvaluationResult{Result: domain.Pass, Reasons: []string{"answer_artifact_ready; no code-quality gate requested"}}}
		if err := tx.InsertBatch(ctx, batch); err != nil {
			return err
		}
		x.step.Status = domain.StepAccepted
		x.step.CurrentBatchID = batch.ID
		if err := tx.CASStep(ctx, x.step, x.step.Version); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "answer.accepted", EntityID: string(id), Payload: batch.ID, CreatedAt: s.now().UTC().UnixMilli()})
	})
}
func (s *Service) verifyInquiryArtifact(ctx context.Context, c domain.Candidate) error {
	if c.Target.Kind != domain.TargetArtifact {
		return domain.ErrInvalidRequest
	}
	if err := s.verifyCandidateEvidence(ctx, c); err != nil {
		return err
	}
	raw, err := s.evidence.Read(ctx, c.Report)
	if err != nil {
		return err
	}
	report, err := domain.ParseWorkerReport(raw)
	if err != nil {
		return err
	}
	if report.Intent != "completed" || report.Artifact == nil || !report.Artifact.Valid() {
		return domain.ErrEvidenceUnavailable
	}
	var body domain.ArtifactRef
	if err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		body, err = tx.ReadArtifact(ctx, c.Target.Artifact.ID)
		return err
	}); err != nil {
		return err
	}
	content, err := s.evidence.Read(ctx, body)
	if err != nil {
		return err
	}
	if !bytes.Equal(content, []byte(report.Artifact.Content)) {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}

func sameCandidate(a, b domain.Candidate) bool {
	return a.StepID == b.StepID && a.AttemptID == b.AttemptID && a.PlanRevision == b.PlanRevision && a.Generation == b.Generation && a.Target.Equal(b.Target) && a.Manifest == b.Manifest && a.Report == b.Report
}

func invalidInquiry(x executionState, current, candidate domain.Candidate) bool {
	return !sameCandidate(current, candidate) || !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.run.Request.Goal != domain.GoalAnswer || x.step.Spec.Mutable || x.step.Spec.Kind != domain.StepWork || len(x.step.Spec.RequiredRoles) > 0 || len(x.step.Spec.Checks) > 0 || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete || x.attempt.Dirty || x.attempt.OutputRef != candidate.Report.ID
}
