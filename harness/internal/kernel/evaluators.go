package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

func (s *Service) AllocateEvaluators(ctx context.Context, batchID string) ([]domain.Attempt, error) {
	snapshot, err := s.store.ReadBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	scopes, inputs, err := s.prepareEvaluatorInputs(ctx, snapshot)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(snapshot.Roles))
	for i := range ids {
		ids[i], err = newID()
		if err != nil {
			return nil, err
		}
	}
	var attempts []domain.Attempt
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		b, step, err := activeBatch(ctx, tx, batchID)
		if err != nil {
			return err
		}
		outcome, complete := b.CheckOutcome()
		if b.Version != snapshot.Version || b.Status != "checks" || !complete || outcome.Result != domain.Pass || len(b.Roles) == 0 {
			return domain.ErrConflict
		}
		for _, check := range b.Checks {
			e, err := tx.ReadEffect(ctx, checkEffectID(b.ID, check.ID))
			if err != nil {
				return err
			}
			if e.State != "succeeded" {
				return domain.ErrConflict
			}
		}
		if err := reserveCalls(ctx, tx, b.RunID, int64(len(b.Roles)), true); err != nil {
			return err
		}
		timed, err := reserveModelTime(ctx, tx, b.RunID, true, inputs...)
		if err != nil {
			return err
		}
		attempts = make([]domain.Attempt, 0, len(b.Roles))
		for i, role := range b.Roles {
			current, err := evaluatorInputScope(ctx, tx, b.ID, role)
			if err != nil {
				return err
			}
			if !scopes[i].SameAuthority(current) {
				return domain.ErrConflict
			}
			if err := tx.PutArtifact(ctx, inputs[i].Manifest); err != nil {
				return err
			}
			a := domain.Attempt{ID: domain.AttemptID(ids[i]), BatchID: b.ID, RunID: b.RunID, StepID: b.StepID, PlanRevision: b.PlanRevision, WorkspaceID: step.Spec.WorkspaceID, Generation: b.Generation, Status: domain.AttemptAllocated, Role: role, Purpose: "evaluate", TokenHash: tokenHash("unissued:" + ids[i]), Deadline: s.now().UTC().UnixMilli() + inputs[i].TimeoutMillis, InputRef: inputs[i].Manifest.ID}
			if timed {
				a.ModelTimeReservationMillis = inputs[i].TimeoutMillis
			}
			if err := tx.InsertAttempt(ctx, a); err != nil {
				return err
			}
			if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID("start:" + ids[i]), RunID: b.RunID, AttemptID: a.ID, Kind: "start_attempt", Key: "start:" + ids[i], State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
				return err
			}
			if err := s.callEvent(ctx, tx, a, "attempt.allocated", "{}"); err != nil {
				return err
			}
			attempts = append(attempts, a)
			b.Members = append(b.Members, domain.EvaluationMember{Role: role, AttemptID: a.ID})
		}
		b.Status = "evaluating"
		return tx.CASBatch(ctx, b, b.Version)
	})
	if err != nil {
		return nil, withBudgetDemand(err, true, inputs...)
	}
	return attempts, nil
}
func (s *Service) RecordEvaluationOutput(ctx context.Context, id domain.AttemptID, ref domain.ArtifactRef) error {
	if err := s.verifyEvidence(ctx, ref); err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		a, err := tx.ReadAttempt(ctx, id)
		if err != nil {
			return err
		}
		if a.BatchID == "" || a.Status != domain.AttemptExited || !a.CleanupComplete || a.OutputRef != ref.ID {
			return domain.ErrConflict
		}
		b, _, err := activeBatch(ctx, tx, a.BatchID)
		if err != nil {
			return err
		}
		if b.Status != "evaluating" {
			return domain.ErrConflict
		}
		i := slices.IndexFunc(b.Members, func(m domain.EvaluationMember) bool { return m.AttemptID == id && m.Role == a.Role })
		if i < 0 {
			return domain.ErrConflict
		}
		if b.Members[i].Report.Valid() {
			if b.Members[i].Report == ref {
				return nil
			}
			return domain.ErrConflict
		}
		if err := tx.PutArtifact(ctx, ref); err != nil {
			return err
		}
		b.Members[i].Report = ref
		return tx.CASBatch(ctx, b, b.Version)
	})
}

// Collection and batch attachment share the same transaction, including while another role waits.
func attachCollectedEvaluation(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	step, err := tx.ReadStep(ctx, a.StepID)
	if err != nil {
		return err
	}
	if slices.Contains(step.Spec.ManagedRoles, a.Role) {
		ok, err := managedReceipt(ctx, tx, a)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrEvidenceUnavailable
		}
	}
	b, err := tx.ReadBatch(ctx, a.BatchID)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(b.Members, func(m domain.EvaluationMember) bool { return m.AttemptID == a.ID && m.Role == a.Role })
	if index < 0 {
		return domain.ErrConflict
	}
	ref, err := tx.ReadArtifact(ctx, a.OutputRef)
	if err != nil {
		return err
	}
	if b.Members[index].Report.Valid() {
		if b.Members[index].Report != ref {
			return domain.ErrConflict
		}
		if !a.Dirty || b.SourceChanged {
			return nil
		}
	}
	b.Members[index].Report = ref
	b.SourceChanged = b.SourceChanged || a.Dirty
	return tx.CASBatch(ctx, b, b.Version)
}
func (s *Service) RecoverEvaluationOutput(ctx context.Context, id domain.AttemptID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		a, err := tx.ReadAttempt(ctx, id)
		if err != nil {
			return err
		}
		if a.BatchID == "" || a.Status != domain.AttemptExited || !a.CleanupComplete {
			return domain.ErrConflict
		}
		return attachCollectedEvaluation(ctx, tx, a)
	})
}
