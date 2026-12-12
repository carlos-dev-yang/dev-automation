package kernel

import (
	"bytes"
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

func (s *Service) FinishVerification(ctx context.Context, id string, observed domain.Target) (domain.EvaluationResult, error) {
	b, err := s.store.ReadBatch(ctx, id)
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	if b.Status == "finished" || !b.Target.Equal(observed) {
		return domain.EvaluationResult{}, domain.ErrConflict
	}
	return s.finishVerification(ctx, b, domain.TargetObservation{Target: observed}, domain.ArtifactRef{})
}

// The coordinator supplies a fresh physical observation bound to this batch version.
func (s *Service) finishObservedVerification(ctx context.Context, b domain.EvaluationBatch, observation domain.TargetObservation) (domain.EvaluationResult, error) {
	if !observation.Target.Valid() || s.evidence == nil {
		return domain.EvaluationResult{}, domain.ErrEvidenceUnavailable
	}
	raw, err := domain.EncodeStrict(struct {
		BatchID     string                   `json:"batch_id"`
		Version     int64                    `json:"version"`
		Observation domain.TargetObservation `json:"observation"`
	}{b.ID, b.Version, observation})
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	staged, err := s.evidence.Stage(ctx, bytes.NewReader(raw), domain.MaxArtifactBytes)
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	ref, err := s.evidence.Finalize(ctx, staged)
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	return s.finishVerification(ctx, b, observation, ref)
}

func (s *Service) finishVerification(ctx context.Context, b domain.EvaluationBatch, observation domain.TargetObservation, observationRef domain.ArtifactRef) (domain.EvaluationResult, error) {
	if b.ReviewDeferred && !observationRef.Valid() {
		return domain.EvaluationResult{}, domain.ErrUnsupported
	}
	if b.PlanningContext != nil {
		if err := s.verifyCandidateEvidence(ctx, b.PlanningContext.Candidate); err != nil {
			return domain.EvaluationResult{}, err
		}
	}
	changed := observation.Dirty || !observation.Target.Equal(b.Target)
	outcome, err := s.verificationOutcome(ctx, b, changed)
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	candidate, err := s.store.ReadCandidate(ctx, b.StepID)
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	if err := s.verifyCandidateEvidence(ctx, candidate); err != nil {
		return domain.EvaluationResult{}, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, step, err := activeBatch(ctx, tx, b.ID)
		if err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, b.RunID, b.PlanRevision)
		if err != nil {
			return err
		}
		if err := batchPlanningContext(ctx, tx, step, plan.Plan, b); err != nil {
			return err
		}
		if current.Version != b.Version {
			return domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, b.StepID)
		if err != nil {
			return err
		}
		if !candidate.Target.Equal(b.Target) || candidate.PlanRevision != b.PlanRevision || candidate.Generation != b.Generation {
			return domain.ErrConflict
		}
		if err := batchQuiescent(ctx, tx, b); err != nil {
			return err
		}
		status := domain.StepErrored
		switch outcome.Result {
		case domain.Pass:
			status = domain.StepAccepted
		case domain.Fail:
			status = domain.StepRejected
		}
		if err := domain.CheckStepTransition(step.Spec.Kind, step.Status, status, verificationFacts(step.Spec.WorkspaceID != "")); err != nil {
			return err
		}
		step.Status = status
		if observationRef.Valid() {
			if err := tx.PutArtifact(ctx, observationRef); err != nil {
				return err
			}
			if err := tx.AppendEvent(ctx, domain.Event{RunID: b.RunID, Kind: "verification.observed", EntityID: b.ID, Payload: observationRef.ID, CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
				return err
			}
		}
		b.SourceChanged = b.SourceChanged || changed
		b.Status = "finished"
		b.Result = outcome
		if err := tx.CASBatch(ctx, b, b.Version); err != nil {
			return err
		}
		if err := tx.CASStep(ctx, step, step.Version); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: b.RunID, Kind: "verification.finished", EntityID: b.ID, Payload: string(outcome.Result), CreatedAt: s.now().UTC().UnixMilli()})
	})
	if err != nil {
		return domain.EvaluationResult{}, err
	}
	return outcome, nil
}
func (s *Service) verificationOutcome(ctx context.Context, b domain.EvaluationBatch, changed bool) (domain.EvaluationResult, error) {
	outcome, complete := b.CheckOutcome()
	if !complete && !b.SourceChanged {
		return domain.EvaluationResult{}, domain.ErrConflict
	}
	for _, check := range b.CheckResults {
		if err := s.verifyEvidence(ctx, check.Output); err != nil {
			return domain.EvaluationResult{}, err
		}
	}
	if b.SourceChanged {
		outcome.Result = domain.Error
		outcome.Reasons = append(outcome.Reasons, "verification_mutated_source")
	}
	if outcome.Result == domain.Pass && len(b.Roles) > 0 && (!changed || b.Status == "evaluating") {
		evaluated, err := s.evaluateBatch(ctx, b)
		if err != nil {
			return domain.EvaluationResult{}, err
		}
		outcome = evaluated
	}
	if changed {
		outcome.Result = domain.Error
		outcome.Reasons = append(outcome.Reasons, "candidate_changed_after_verification")
	}
	if b.ReviewDeferred && outcome.Result == domain.Pass {
		outcome.Reasons = append(outcome.Reasons, "quality_deferred_to_final")
	}
	return outcome, nil
}
func (s *Service) evaluateBatch(ctx context.Context, b domain.EvaluationBatch) (domain.EvaluationResult, error) {
	if (b.Status != "evaluating" && b.Status != "finished") || len(b.Members) != len(b.Roles) {
		return domain.EvaluationResult{}, domain.ErrConflict
	}
	reports := make([]domain.Report, 0, len(b.Members))
	availability := map[string]bool{}
	parseErrors := []string{}
	for _, member := range b.Members {
		if !member.Report.Valid() {
			return domain.EvaluationResult{}, domain.ErrConflict
		}
		if s.evidence == nil {
			return domain.EvaluationResult{}, domain.ErrEvidenceUnavailable
		}
		raw, err := s.evidence.Read(ctx, member.Report)
		if err != nil {
			return domain.EvaluationResult{}, errors.Join(domain.ErrEvidenceUnavailable, err)
		}
		report, err := domain.ParseReport(raw)
		if err != nil || report.Role != member.Role {
			parseErrors = append(parseErrors, "invalid report: "+member.Role)
			continue
		}
		for _, id := range report.EvidenceRefs {
			var ref domain.ArtifactRef
			err := s.store.Transact(ctx, func(tx ports.StateTx) error { var err error; ref, err = tx.ReadArtifact(ctx, id); return err })
			if errors.Is(err, domain.ErrNotFound) {
				availability[id] = false
				continue
			}
			if err != nil {
				return domain.EvaluationResult{}, err
			}
			availability[id] = s.verifyEvidence(ctx, ref) == nil
		}
		reports = append(reports, report)
	}
	var basis *domain.ObservationBasis
	manifest := ""
	if slices.Contains(b.Requirements, domain.IntentReview) {
		candidate, err := s.store.ReadCandidate(ctx, b.StepID)
		if err != nil {
			return domain.EvaluationResult{}, err
		}
		if !candidate.Target.Equal(b.Target) || candidate.PlanRevision != b.PlanRevision || candidate.Generation != b.Generation {
			return domain.EvaluationResult{}, domain.ErrConflict
		}
		manifest = candidate.Manifest.ID
		basis, err = s.observationBasis(ctx, b, candidate.AttemptID, availability)
		if err != nil {
			return domain.EvaluationResult{}, err
		}
	}
	result := domain.Evaluate(domain.EvaluationContract{Basis: basis, CandidateEvidence: manifest, Target: b.Target, ContractHash: b.ContractHash, Roles: b.Roles, Requirements: b.Requirements}, reports, availability)
	if len(parseErrors) > 0 {
		if result.Result != domain.Fail {
			result.Result = domain.Error
		}
		result.Reasons = append(result.Reasons, parseErrors...)
	}
	return result, nil
}

func batchQuiescent(ctx context.Context, tx ports.StateTx, b domain.EvaluationBatch) error {
	for _, check := range b.Checks {
		e, err := tx.ReadEffect(ctx, checkEffectID(b.ID, check.ID))
		if err != nil {
			return err
		}
		if e.State != "succeeded" && e.State != "cancelled" {
			return domain.ErrConflict
		}
	}
	for _, member := range b.Members {
		a, err := tx.ReadAttempt(ctx, member.AttemptID)
		if err != nil {
			return err
		}
		if a.Status != domain.AttemptExited || !a.CleanupComplete || !memberBinding(a, b, member) {
			return domain.ErrConflict
		}
	}

	return nil
}

func memberBinding(a domain.Attempt, b domain.EvaluationBatch, m domain.EvaluationMember) bool {
	return a.ID == m.AttemptID && a.RunID == b.RunID && a.StepID == b.StepID && a.PlanRevision == b.PlanRevision && a.Generation == b.Generation && a.BatchID == b.ID && a.Role == m.Role && a.OutputRef == m.Report.ID
}
