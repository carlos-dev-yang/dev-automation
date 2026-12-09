package sqlite

import (
	"context"
	"database/sql"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const attemptColumns = `id,run_id,step_id,plan_revision,coalesce(workspace_id,''),coalesce(generation,0),status,role,purpose,token_hash,token_revoked,deadline,input_ref,mutable,handle_json,output_ref,cleanup_complete,dirty,batch_id,start_outcome,exit_known,exit_code,transcript_ref,usage_json,raw_output_ref,model_time_reservation`

type scanner interface{ Scan(...any) error }

func scanAttempt(row scanner) (domain.Attempt, error) {
	var a domain.Attempt
	var handle, usage string
	err := row.Scan(&a.ID, &a.RunID, &a.StepID, &a.PlanRevision, &a.WorkspaceID, &a.Generation, &a.Status, &a.Role, &a.Purpose, &a.TokenHash, &a.TokenRevoked, &a.Deadline, &a.InputRef, &a.Mutable, &handle, &a.OutputRef, &a.CleanupComplete, &a.Dirty, &a.BatchID, &a.StartOutcome, &a.ExitCode.Known, &a.ExitCode.Value, &a.TranscriptRef, &usage, &a.RawOutputRef, &a.ModelTimeReservationMillis)
	if err != nil {
		return a, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(usage), &a.Usage); err != nil {
		return a, err
	}
	if !a.Usage.Valid() {
		return a, domain.ErrInvalidRequest
	}
	err = domain.DecodeStrict([]byte(handle), &a.Handle)
	return a, err
}
func (t *transaction) ReadAttempt(ctx context.Context, id domain.AttemptID) (domain.Attempt, error) {
	return scanAttempt(t.tx.QueryRowContext(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE id=?", id))
}
func (t *transaction) WriteAttempt(ctx context.Context, a domain.Attempt, expected domain.AttemptStatus) error {
	b, err := domain.EncodeStrict(a.Handle)
	if err != nil {
		return err
	}
	usage, err := domain.EncodeStrict(a.Usage)
	if err != nil || !a.Usage.Valid() {
		return domain.ErrInvalidRequest
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE attempts SET status=?,token_hash=?,token_revoked=?,handle_json=?,output_ref=?,cleanup_complete=?,dirty=?,start_outcome=?,exit_known=?,exit_code=?,transcript_ref=?,usage_json=?,raw_output_ref=? WHERE id=? AND status=?`, a.Status, a.TokenHash, a.TokenRevoked, string(b), a.OutputRef, a.CleanupComplete, a.Dirty, a.StartOutcome, a.ExitCode.Known, a.ExitCode.Value, a.TranscriptRef, string(usage), a.RawOutputRef, a.ID, expected)
	return changed(result, err)
}

const effectSQL = `SELECT id,run_id,coalesce(attempt_id,''),kind,idempotency_key,state,payload,created_at,execution_tries,management_deadline,next_eligible_at,cleanup_try_limit FROM effects`

func scanEffect(row scanner) (domain.Effect, error) {
	var e domain.Effect
	err := row.Scan(&e.ID, &e.RunID, &e.AttemptID, &e.Kind, &e.Key, &e.State, &e.Payload, &e.CreatedAt, &e.ExecutionTries, &e.ManagementDeadline, &e.NextEligibleAt, &e.CleanupTryLimit)
	return e, mapError(err)
}
func (t *transaction) ReadEffect(ctx context.Context, id domain.EffectID) (domain.Effect, error) {
	return scanEffect(t.tx.QueryRowContext(ctx, effectSQL+" WHERE id=?", id))
}
func (t *transaction) ReadEffectByKey(ctx context.Context, key string) (domain.Effect, error) {
	return scanEffect(t.tx.QueryRowContext(ctx, effectSQL+" WHERE idempotency_key=?", key))
}
func (t *transaction) WriteManagedEffect(ctx context.Context, e domain.Effect, expected string) error {
	r, err := t.tx.ExecContext(ctx, `UPDATE effects SET state=?,execution_tries=?,management_deadline=?,next_eligible_at=?,payload=?,cleanup_try_limit=? WHERE id=? AND state=?`, e.State, e.ExecutionTries, e.ManagementDeadline, e.NextEligibleAt, e.Payload, e.CleanupTryLimit, e.ID, expected)
	return changed(r, err)
}
func (t *transaction) SetEffectState(ctx context.Context, id domain.EffectID, from, to string) error {
	result, err := t.tx.ExecContext(ctx, "UPDATE effects SET state=? WHERE id=? AND state=?", to, id, from)
	return changed(result, err)
}
func (t *transaction) SetWorkspaceReservation(ctx context.Context, id domain.WorkspaceID, owner domain.RunID, generation int64, state string) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation=?,owner_run_id=CASE WHEN ?='free' THEN NULL ELSE owner_run_id END WHERE id=? AND owner_run_id=? AND generation=? AND lifecycle='active'`, state, state, id, owner, generation)
	return changed(result, err)
}
func scanReceipt(row *sql.Row) (domain.Receipt, error) {
	var r domain.Receipt
	var raw string
	err := row.Scan(&r.ID, &r.RunID, &r.AttemptID, &r.PayloadHash, &raw)
	if err != nil {
		return r, mapError(err)
	}
	err = domain.DecodeStrict([]byte(raw), &r.Submission)
	return r, err
}

const receiptColumns = `SELECT command_id,run_id,attempt_id,payload_hash,submission_json FROM command_receipts`

func (t *transaction) FindReceipt(ctx context.Context, id domain.AttemptID, command string) (domain.Receipt, error) {
	return scanReceipt(t.tx.QueryRowContext(ctx, receiptColumns+" WHERE attempt_id=? AND command_id=?", id, command))
}
func (t *transaction) SubmissionForAttempt(ctx context.Context, id domain.AttemptID) (domain.Receipt, error) {
	return scanReceipt(t.tx.QueryRowContext(ctx, receiptColumns+" WHERE attempt_id=?", id))
}
func (t *transaction) InsertReceipt(ctx context.Context, r domain.Receipt) error {
	b, err := domain.EncodeStrict(r.Submission)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO command_receipts(attempt_id,command_id,run_id,payload_hash,submission_json) VALUES(?,?,?,?,?)", r.AttemptID, r.ID, r.RunID, r.PayloadHash, string(b))
	return mapError(err)
}

const decisionColumns = `SELECT id,run_id,step_id,attempt_id,plan_revision,question,answer,status,resume_purpose,details_json,progress_ref,verification_batch_id FROM decisions`

func scanDecision(row *sql.Row) (domain.Decision, error) {
	var d domain.Decision
	var question, raw string
	err := row.Scan(&d.ID, &d.RunID, &d.StepID, &d.AttemptID, &d.PlanRevision, &question, &d.Answer, &d.Status, &d.ResumePurpose, &raw, &d.ProgressRef, &d.VerificationBatchID)
	if err != nil {
		return d, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &d.Details); err != nil {
		return d, err
	}
	if d.Details.Question != question || !d.Details.Valid() {
		return d, domain.ErrEvidenceUnavailable
	}
	return d, nil
}
func (t *transaction) InsertDecision(ctx context.Context, d domain.Decision) error {
	if !d.Details.Valid() {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(d.Details)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO decisions(id,run_id,step_id,attempt_id,plan_revision,question,answer,status,details_json,progress_ref,verification_batch_id) VALUES(?,?,?,?,?,?,?,?,?,?,?)", d.ID, d.RunID, d.StepID, d.AttemptID, d.PlanRevision, d.Details.Question, d.Answer, d.Status, string(raw), d.ProgressRef, d.VerificationBatchID)
	return mapError(err)
}
func (t *transaction) ReadDecision(ctx context.Context, id string) (domain.Decision, error) {
	return scanDecision(t.tx.QueryRowContext(ctx, decisionColumns+" WHERE id=?", id))
}
func (t *transaction) DecisionForAttempt(ctx context.Context, id domain.AttemptID) (domain.Decision, error) {
	return scanDecision(t.tx.QueryRowContext(ctx, decisionColumns+" WHERE attempt_id=?", id))
}
func (s *Store) PendingDecision(ctx context.Context, id domain.RunID) (domain.Decision, error) {
	return scanDecision(s.db.QueryRowContext(ctx, decisionColumns+" WHERE run_id=? AND status='open' ORDER BY id LIMIT 1", id))
}
func (t *transaction) PendingDecision(ctx context.Context, id domain.RunID) (domain.Decision, error) {
	return scanDecision(t.tx.QueryRowContext(ctx, decisionColumns+" WHERE run_id=? AND status='open' ORDER BY id LIMIT 1", id))
}
func (t *transaction) AnswerDecision(ctx context.Context, id, answer string) error {
	result, err := t.tx.ExecContext(ctx, "UPDATE decisions SET answer=?,status='answered',resume_purpose='decision_resume' WHERE id=? AND status='open'", answer, id)
	return changed(result, err)
}

func (t *transaction) FindStartEffect(ctx context.Context, id domain.AttemptID) (domain.Effect, error) {
	var effectID domain.EffectID
	if err := t.tx.QueryRowContext(ctx, `SELECT id FROM effects WHERE attempt_id=? AND kind='start_attempt'`, id).Scan(&effectID); err != nil {
		return domain.Effect{}, mapError(err)
	}
	return t.ReadEffect(ctx, effectID)
}

func (t *transaction) FindAttemptByTokenHash(ctx context.Context, hash string) (domain.Attempt, error) {
	if len(hash) != 64 {
		return domain.Attempt{}, domain.ErrUnauthorized
	}
	return scanAttempt(t.tx.QueryRowContext(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE token_hash=?", hash))
}
