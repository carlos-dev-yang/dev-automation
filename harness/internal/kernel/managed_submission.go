package kernel

import (
	"bytes"
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// SubmitManagedReport selects the schema from persisted authority, never from a
// caller's desired role. Worker and evaluator receipts share durable transport.
func (s *Service) SubmitManagedReport(ctx context.Context, token, command, project string, raw []byte) (domain.Receipt, error) {
	if token == "" || len(token) > 512 || command == "" || len(command) > 256 || len(raw) > 1<<20 {
		return domain.Receipt{}, domain.ErrInvalidRequest
	}
	var attempt domain.Attempt
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var e error
		attempt, e = tx.FindAttemptByTokenHash(ctx, tokenHash(token))
		return e
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Receipt{}, domain.ErrUnauthorized
	}
	if err != nil {
		return domain.Receipt{}, err
	}
	if attempt.BatchID == "" {
		return s.SubmitWorkerReport(ctx, token, command, project, raw)
	}
	return s.submitEvaluationReport(ctx, token, command, project, raw)
}
func (s *Service) receiptMatches(ctx context.Context, receipt domain.Receipt, canonical []byte) error {
	var ref domain.ArtifactRef
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var e error
		ref, e = tx.ReadArtifact(ctx, receipt.Submission.ReportRef)
		return e
	})
	if err != nil {
		return err
	}
	if err := s.verifyEvidence(ctx, ref); err != nil {
		return err
	}
	saved, err := s.evidence.Read(ctx, ref)
	if err != nil {
		return err
	}
	if !bytes.Equal(saved, canonical) {
		return domain.ErrConflict
	}
	return nil
}
func (s *Service) storeSubmittedReport(ctx context.Context, raw []byte) (domain.ArtifactRef, error) {
	if s.evidence == nil {
		return domain.ArtifactRef{}, domain.ErrEvidenceUnavailable
	}
	staged, err := s.evidence.Stage(ctx, bytes.NewReader(raw), 1<<20)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	ref, err := s.evidence.Finalize(ctx, staged)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	if err := s.RegisterEvidence(ctx, ref); err != nil {
		return domain.ArtifactRef{}, err
	}
	return ref, nil
}
