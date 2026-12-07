package kernel

import (
	"bytes"
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// AuthenticateWorkerToken recognizes identity only. Every operation independently
// authorizes its action; revoked tokens can only retrieve an identical receipt.
func (s *Service) AuthenticateWorkerToken(ctx context.Context, token string) error {
	if token == "" || len(token) > 512 {
		return domain.ErrUnauthorized
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		_, err := tx.FindAttemptByTokenHash(ctx, tokenHash(token))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return err
	})
}

func (s *Service) SubmitWorkerReport(ctx context.Context, token, commandID, project string, raw []byte) (domain.Receipt, error) {
	if token == "" || len(token) > 512 || commandID == "" || len(commandID) > 256 || len(raw) > 1<<20 {
		return domain.Receipt{}, domain.ErrInvalidRequest
	}
	report, err := domain.ParseWorkerReport(raw)
	if err != nil {
		return domain.Receipt{}, err
	}
	canonical, err := domain.EncodeStrict(report)
	if err != nil {
		return domain.Receipt{}, err
	}
	attempt, existing, err := s.workerSubmissionScope(ctx, token, commandID, project)
	if err != nil {
		return domain.Receipt{}, err
	}
	if existing != nil {
		var ref domain.ArtifactRef
		err := s.store.Transact(ctx, func(tx ports.StateTx) error {
			var readErr error
			ref, readErr = tx.ReadArtifact(ctx, existing.Submission.ReportRef)
			return readErr
		})
		if err != nil {
			return domain.Receipt{}, err
		}
		if err := s.verifyEvidence(ctx, ref); err != nil {
			return domain.Receipt{}, err
		}
		saved, err := s.evidence.Read(ctx, ref)
		if err != nil {
			return domain.Receipt{}, err
		}
		if !bytes.Equal(saved, canonical) {
			return domain.Receipt{}, domain.ErrConflict
		}
		return *existing, nil
	}
	if s.evidence == nil {
		return domain.Receipt{}, domain.ErrEvidenceUnavailable
	}
	staged, err := s.evidence.Stage(ctx, bytes.NewReader(canonical), 1<<20)
	if err != nil {
		return domain.Receipt{}, err
	}
	ref, err := s.evidence.Finalize(ctx, staged)
	if err != nil {
		return domain.Receipt{}, err
	}
	if err := s.RegisterEvidence(ctx, ref); err != nil {
		return domain.Receipt{}, err
	}
	submission, err := report.Submission(ref.ID)
	if err != nil {
		return domain.Receipt{}, err
	}
	// SubmitAttempt rechecks authority after evidence I/O. A save failure or a
	// concurrent cancel never acknowledges submission or queues a stop as success.
	return s.SubmitAttempt(ctx, domain.SubmitCommand{CommandID: commandID, AttemptID: attempt.ID, Token: token, PlanRevision: attempt.PlanRevision, Generation: attempt.Generation, Submission: submission})
}

func (s *Service) workerSubmissionScope(ctx context.Context, token, commandID, project string) (domain.Attempt, *domain.Receipt, error) {
	var attempt domain.Attempt
	var receipt *domain.Receipt
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		a, err := tx.FindAttemptByTokenHash(ctx, tokenHash(token))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		x, err := readExecution(ctx, tx, a.ID)
		if err != nil {
			return err
		}
		if project != "" && project != x.run.Request.ProjectID {
			return domain.ErrUnauthorized
		}
		if a.BatchID != "" {
			return domain.ErrUnsupported
		}
		existing, err := tx.FindReceipt(ctx, a.ID, commandID)
		if err == nil {
			attempt = a
			receipt = &existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if !s.canSubmit(x, a.PlanRevision, a.Generation) {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, a); err != nil {
			return err
		}
		attempt = a
		return nil
	})
	return attempt, receipt, err
}
func (s *Service) canSubmit(x executionState, revision, generation int64) bool {
	return x.current() && x.run.Status == domain.RunActive && !x.run.CancelRequested && !x.attempt.TokenRevoked && x.attempt.BatchID == "" && (x.attempt.Status == domain.AttemptRunning || x.attempt.Status == domain.AttemptStarting) && x.attempt.Deadline > s.now().UTC().UnixMilli() && revision == x.attempt.PlanRevision && generation == x.attempt.Generation
}

// resolveCollectedSubmission keeps process exit/dirty/usage observations intact.
// A durable authenticated receipt supplies the report when stopping the worker
// prevented the CLI from emitting its final file; it never supplies a verdict.
func (s *Service) resolveCollectedSubmission(ctx context.Context, id domain.AttemptID, result domain.CollectedResult) (domain.CollectedResult, error) {
	var ref domain.ArtifactRef
	var receipt domain.Receipt
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		a, err := tx.ReadAttempt(ctx, id)
		if err != nil {
			return err
		}
		if a.BatchID != "" {
			return nil
		}
		receipt, err = tx.SubmissionForAttempt(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		ref, err = tx.ReadArtifact(ctx, receipt.Submission.ReportRef)
		return err
	})
	if err != nil {
		return result, err
	}
	if ref.ID == "" {
		return result, nil
	}
	if err := s.verifyEvidence(ctx, ref); err != nil {
		return result, err
	}
	raw, err := s.evidence.Read(ctx, ref)
	if err != nil {
		return result, err
	}
	report, err := domain.ParseWorkerReport(raw)
	if err != nil {
		return result, err
	}
	observed, err := report.Submission(ref.ID)
	if err != nil {
		return result, err
	}
	// Dirty is a collection observation and is never accepted from a report.
	observed.Dirty = receipt.Submission.Dirty
	expected, _ := domain.EncodeStrict(receipt.Submission)
	actual, _ := domain.EncodeStrict(observed)
	if !bytes.Equal(expected, actual) {
		return result, domain.ErrConflict
	}
	result.OutputRef = ref.ID
	result.ObservedSubmission = nil
	return result, nil
}
