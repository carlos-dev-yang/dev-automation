package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) observationBasis(ctx context.Context, b domain.EvaluationBatch, producer domain.AttemptID, available map[string]bool) (*domain.ObservationBasis, error) {
	basis := &domain.ObservationBasis{Batch: b.ID, Producer: producer, Checks: b.Checks, Results: b.CheckResults}
	for _, r := range b.CheckResults {
		available[r.Output.ID] = s.verifyEvidence(ctx, r.Output) == nil
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, b.RunID)
		if err != nil {
			return err
		}
		basis.Original = run.Request.Text
		history, err := corrections(ctx, tx, b.RunID)
		if err != nil {
			return err
		}
		for _, d := range history {
			if d.Revision <= b.PlanRevision {
				basis.Answers = append(basis.Answers, d.Answer)
			}
		}
		return nil
	})
	return basis, err
}

func terminalInquiryProof(ctx context.Context, tx ports.StateTx, step domain.Step) error {
	a, err := tx.ReadAttempt(ctx, step.CurrentAttemptID)
	if err != nil {
		return err
	}
	p, err := readManagedProof(ctx, tx, a)
	if err != nil {
		return err
	}
	if !p.complete() || a.StepID != step.ID || a.RunID != step.RunID {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
