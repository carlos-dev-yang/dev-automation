package kernel

import (
	"context"
	"errors"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func evaluationSubmission(report domain.Report, ref, batch string) domain.Submission {
	return domain.Submission{Kind: "completed", ReportRef: ref, ProgressRef: "batch:" + batch, Target: report.Target}
}
func (s *Service) submitEvaluationReport(ctx context.Context, token, command, project string, raw []byte) (domain.Receipt, error) {
	report, err := domain.ParseReport(raw)
	if err != nil {
		return domain.Receipt{}, err
	}
	canonical, err := domain.EncodeStrict(report)
	if err != nil {
		return domain.Receipt{}, err
	}
	var existing *domain.Receipt
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		_, r, e := s.evaluationSubmissionScope(ctx, tx, token, command, project, report)
		existing = r
		return e
	})
	if err != nil {
		return domain.Receipt{}, err
	}
	if existing != nil {
		return *existing, s.receiptMatches(ctx, *existing, canonical)
	}
	ref, err := s.storeSubmittedReport(ctx, canonical)
	if err != nil {
		return domain.Receipt{}, err
	}
	var receipt domain.Receipt
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, prior, err := s.evaluationSubmissionScope(ctx, tx, token, command, project, report)
		if err != nil {
			return err
		}
		if prior != nil {
			if prior.Submission.ReportRef != ref.ID {
				return domain.ErrConflict
			}
			receipt = *prior
			return nil
		}
		c := domain.SubmitCommand{CommandID: command, AttemptID: x.attempt.ID, PlanRevision: x.attempt.PlanRevision, Generation: x.attempt.Generation, Submission: evaluationSubmission(report, ref.ID, x.attempt.BatchID)}
		receipt = domain.Receipt{ID: command, RunID: x.run.ID, AttemptID: x.attempt.ID, PayloadHash: c.Hash(), Submission: c.Submission}
		if err := tx.InsertReceipt(ctx, receipt); err != nil {
			return err
		}
		if err := s.recordTool(ctx, tx, x.attempt, "mcp.submit"); err != nil {
			return err
		}
		x.attempt.TokenRevoked = true
		if err := tx.WriteAttempt(ctx, x.attempt, x.attempt.Status); err != nil {
			return err
		}
		// Keep Step verifying and the batch evaluating. A receipt is not a collected report.
		stop := domain.Effect{ID: domain.EffectID("evaluation-stop:" + string(x.attempt.ID)), RunID: x.run.ID, AttemptID: x.attempt.ID, Kind: "stop_attempt", Key: managementKey("stop_attempt", x.attempt.ID), State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}
		if err := tx.InsertEffect(ctx, stop); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "evaluation.submitted", EntityID: string(x.attempt.ID), Payload: command, CreatedAt: s.now().UTC().UnixMilli()})
	})
	if err != nil {
		return domain.Receipt{}, err
	}
	return receipt, nil
}
func (s *Service) evaluationSubmissionScope(ctx context.Context, tx ports.StateTx, token, command, project string, report domain.Report) (executionState, *domain.Receipt, error) {
	var x executionState
	a, err := tx.FindAttemptByTokenHash(ctx, tokenHash(token))
	if errors.Is(err, domain.ErrNotFound) {
		return x, nil, domain.ErrUnauthorized
	}
	if err != nil {
		return x, nil, err
	}
	x, err = readExecution(ctx, tx, a.ID)
	if err != nil {
		return x, nil, err
	}
	if a.BatchID == "" || (project != "" && project != x.run.Request.ProjectID) {
		return x, nil, domain.ErrUnauthorized
	}
	receipt, err := tx.FindReceipt(ctx, a.ID, command)
	if err == nil {
		return x, &receipt, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return x, nil, err
	}
	if !x.current() || x.run.Status != domain.RunActive || x.run.CancelRequested || a.TokenRevoked || (a.Status != domain.AttemptStarting && a.Status != domain.AttemptRunning) || a.Deadline <= s.now().UTC().UnixMilli() {
		return x, nil, domain.ErrConflict
	}
	if err := checkLease(ctx, tx, a); err != nil {
		return x, nil, err
	}
	b, err := tx.ReadBatch(ctx, a.BatchID)
	if err != nil {
		return x, nil, err
	}
	if b.Status != "evaluating" || b.PlanRevision != x.run.PlanRevision || b.Generation != a.Generation || !slices.ContainsFunc(b.Members, func(m domain.EvaluationMember) bool { return m.AttemptID == a.ID && m.Role == a.Role }) || report.Role != a.Role || !report.Target.Equal(b.Target) || report.ContractHash != b.ContractHash {
		return x, nil, domain.ErrConflict
	}
	return x, nil, nil
}
func collectedReceiptSubmission(raw []byte, ref, batch string) (domain.Submission, error) {
	if batch != "" {
		r, err := domain.ParseReport(raw)
		if err != nil {
			return domain.Submission{}, err
		}
		return evaluationSubmission(r, ref, batch), nil
	}
	r, err := domain.ParseWorkerReport(raw)
	if err != nil {
		return domain.Submission{}, err
	}
	return r.Submission(ref)
}
