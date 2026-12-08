package kernel

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) BeginVerification(ctx context.Context, id domain.StepID) (domain.EvaluationBatch, error) {
	candidate, err := s.store.ReadCandidate(ctx, id)
	if err != nil {
		return domain.EvaluationBatch{}, err
	}
	if err := s.verifyCandidateEvidence(ctx, candidate); err != nil {
		return domain.EvaluationBatch{}, err
	}
	bid, err := newID()
	if err != nil {
		return domain.EvaluationBatch{}, err
	}
	var batch domain.EvaluationBatch
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, candidate.AttemptID)
		if err != nil {
			return err
		}
		if err := settledAdvisoryChecks(ctx, tx, x.run.ID); err != nil {
			return err
		}
		x.step, err = tx.ReadStep(ctx, id)
		if err != nil {
			return err
		}
		if err := verificationAuthorized(ctx, tx, x); err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
		if err != nil {
			return err
		}
		if err := plan.Plan.Validate(); err != nil {
			return err
		}
		if len(x.step.Spec.RequiredRoles) == 0 && len(x.step.Spec.Checks) == 0 && !x.step.Spec.ReviewDeferred {
			return domain.ErrUnsupported
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		current, err := tx.ReadCandidate(ctx, id)
		if err != nil {
			return err
		}
		if current.AttemptID != candidate.AttemptID || !current.Target.Equal(candidate.Target) || current.Manifest != candidate.Manifest || current.Report != candidate.Report {
			return domain.ErrConflict
		}
		batch = domain.EvaluationBatch{ReviewDeferred: x.step.Spec.ReviewDeferred, ID: bid, RunID: x.run.ID, StepID: id, PlanRevision: x.run.PlanRevision, Generation: x.attempt.Generation, Version: 1, Status: "checks", Target: candidate.Target, ContractHash: plan.Plan.ContractHash, Roles: x.step.Spec.RequiredRoles, Requirements: x.step.Spec.Requirements, Checks: x.step.Spec.Checks, CheckResults: []domain.CheckResult{}, Members: []domain.EvaluationMember{}}
		batch.PlanningContext, err = planningContext(ctx, tx, domain.InputScope{Step: x.step, Plan: plan.Plan, Purpose: "evaluate"})
		if err != nil {
			return err
		}
		if err := tx.InsertBatch(ctx, batch); err != nil {
			return err
		}
		for _, check := range batch.Checks {
			payload, err := json.Marshal(struct {
				BatchID string `json:"batch_id"`
				CheckID string `json:"check_id"`
			}{bid, check.ID})
			if err != nil {
				return err
			}
			if err := tx.InsertEffect(ctx, domain.Effect{ID: checkEffectID(bid, check.ID), RunID: x.run.ID, Kind: "run_check", Key: "check:" + bid + ":" + check.ID, State: "pending", Payload: string(payload), CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
				return err
			}
		}
		facts := verificationFacts(x.attempt.WorkspaceID != "")
		facts.ExecutionAuthorized = true
		if err := domain.CheckStepTransition(x.step.Spec.Kind, x.step.Status, domain.StepVerifying, facts); err != nil {
			return err
		}
		x.step.Status = domain.StepVerifying
		x.step.CurrentBatchID = bid
		return tx.CASStep(ctx, x.step, x.step.Version)
	})
	if err != nil {
		return domain.EvaluationBatch{}, err
	}
	return batch, nil
}
func verificationFacts(workspace bool) domain.TransitionFacts {
	return domain.TransitionFacts{ExecutionStopped: true, ExecutionCleanupComplete: true, EvidenceReady: true, TargetValid: true, CycleRecorded: true, ReservationHeld: true, WorkspaceRequired: workspace, VerdictValid: true}
}
func checkEffectID(batch, id string) domain.EffectID { return domain.EffectID(batch + ":" + id) }
func activeBatch(ctx context.Context, tx ports.StateTx, id string) (domain.EvaluationBatch, domain.Step, error) {
	b, err := tx.ReadBatch(ctx, id)
	if err != nil {
		return b, domain.Step{}, err
	}
	step, err := tx.ReadStep(ctx, b.StepID)
	if err != nil {
		return b, step, err
	}
	run, err := tx.ReadRun(ctx, b.RunID)
	if err != nil {
		return b, step, err
	}
	if b.ReviewDeferred != step.Spec.ReviewDeferred || run.CancelRequested || run.Status != domain.RunActive || run.PlanRevision != b.PlanRevision || step.CurrentBatchID != b.ID || step.Status != domain.StepVerifying {
		return b, step, domain.ErrConflict
	}
	if step.Spec.WorkspaceID != "" {
		w, err := tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
		if err != nil {
			return b, step, err
		}
		if w.OwnerRunID != run.ID || w.Generation != b.Generation || w.Reservation != "held" {
			return b, step, domain.ErrConflict
		}
	}
	return b, step, nil
}
func (s *Service) BeginCheck(ctx context.Context, batchID, id string) (domain.CheckSpec, error) {
	return s.beginCheck(ctx, batchID, id, nil)
}
func (s *Service) beginCheck(ctx context.Context, batchID, id string, capture *domain.CheckCapture) (domain.CheckSpec, error) {
	var spec domain.CheckSpec
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		b, _, err := activeBatch(ctx, tx, batchID)
		if err != nil {
			return err
		}
		if b.Status != "checks" {
			return domain.ErrConflict
		}
		i := slices.IndexFunc(b.Checks, func(c domain.CheckSpec) bool { return c.ID == id })
		if i < 0 {
			return domain.ErrInvalidRequest
		}
		spec = b.Checks[i]
		// Formal checks are serial: they may produce outputs even though source mutation is forbidden.
		for _, other := range b.Checks {
			e, err := tx.ReadEffect(ctx, checkEffectID(batchID, other.ID))
			if err != nil {
				return err
			}
			if e.State == "executing" || e.State == "unknown" {
				return domain.ErrConflict
			}
		}
		if capture != nil {
			if !capture.Valid() || capture.BatchID != b.ID || capture.CheckID != id || capture.OperationKey != string(checkEffectID(batchID, id)) {
				return domain.ErrInvalidRequest
			}
			resource := domain.Resource{ID: "check:" + capture.OperationKey, OwnerRunID: b.RunID, EffectID: checkEffectID(batchID, id), Kind: "check_capture", Ownership: "exclusive", CleanupPhase: "post_run", State: "present", Version: 1, Check: capture}
			if err := tx.InsertResource(ctx, resource); err != nil {
				return err
			}
		}
		return tx.SetEffectState(ctx, checkEffectID(batchID, id), "pending", "executing")
	})
	return spec, err
}
func (s *Service) RecordCheck(ctx context.Context, batchID string, result domain.CheckResult) error {
	if result.Advisory || result.ObservedSource != nil || !result.Verdict.Valid() {
		return domain.ErrInvalidRequest
	}
	if err := s.verifyEvidence(ctx, result.Output); err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		b, err := tx.ReadBatch(ctx, batchID)
		if err != nil {
			return err
		}
		if b.Status != "checks" || !result.Target.Equal(b.Target) {
			return domain.ErrConflict
		}
		i := slices.IndexFunc(b.Checks, func(c domain.CheckSpec) bool { return c.ID == result.ID })
		if i < 0 || b.Checks[i].DefinitionHash != result.DefinitionHash {
			return domain.ErrInvalidRequest
		}
		if slices.ContainsFunc(b.CheckResults, func(c domain.CheckResult) bool { return c.ID == result.ID }) {
			return domain.ErrConflict
		}
		if result.SourceChanged {
			result.Verdict = domain.Error
		}
		if err := tx.SetEffectState(ctx, checkEffectID(batchID, result.ID), "executing", "succeeded"); err != nil {
			return err
		}
		if err := tx.PutArtifact(ctx, result.Output); err != nil {
			return err
		}
		b.CheckResults = append(b.CheckResults, result)
		if result.SourceChanged {
			b.SourceChanged = true
			for _, remaining := range b.Checks {
				e, err := tx.ReadEffect(ctx, checkEffectID(batchID, remaining.ID))
				if err != nil {
					return err
				}
				if e.State == "pending" {
					if err := tx.SetEffectState(ctx, e.ID, "pending", "cancelled"); err != nil {
						return err
					}
				}
			}
		}
		return tx.CASBatch(ctx, b, b.Version)
	})
}
