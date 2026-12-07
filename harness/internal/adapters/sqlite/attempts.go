package sqlite

import (
	"context"
	"database/sql"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) HasActiveWriter(ctx context.Context) (bool, error) {
	var n int
	err := t.tx.QueryRowContext(ctx, `SELECT count(*) FROM attempts WHERE mutable=1 AND status IN ('allocated','starting','running','stopping','collecting','unknown')`).Scan(&n)
	return n > 0, err
}
func (t *transaction) InsertAttempt(ctx context.Context, a domain.Attempt) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO attempts(id,run_id,step_id,plan_revision,workspace_id,generation,status,role,purpose,token_hash,token_revoked,deadline,input_ref,mutable,batch_id) VALUES(?,?,?,?,NULLIF(?,''),?,?,?,?,?,?,?,?,?,?)`, a.ID, a.RunID, a.StepID, a.PlanRevision, a.WorkspaceID, a.Generation, a.Status, a.Role, a.Purpose, a.TokenHash, a.TokenRevoked, a.Deadline, a.InputRef, a.Mutable, a.BatchID)
	return mapError(err)
}
func (t *transaction) RevokeRunTokens(ctx context.Context, id domain.RunID) error {
	_, err := t.tx.ExecContext(ctx, "UPDATE attempts SET token_revoked=1 WHERE run_id=?", id)
	return err
}
func (s *Store) Attempts(ctx context.Context, id domain.RunID) ([]domain.Attempt, error) {
	return readAttempts(ctx, s.db, id)
}
func (t *transaction) Attempts(ctx context.Context, id domain.RunID) ([]domain.Attempt, error) {
	return readAttempts(ctx, t.tx, id)
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readAttempts(ctx context.Context, q queryer, id domain.RunID) ([]domain.Attempt, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE run_id=? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Attempt{}
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
func (t *transaction) InsertEffect(ctx context.Context, e domain.Effect) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO effects(id,run_id,attempt_id,kind,idempotency_key,state,payload,created_at) VALUES(?,?,NULLIF(?,''),?,?,?,?,?)`, e.ID, e.RunID, e.AttemptID, e.Kind, e.Key, e.State, e.Payload, e.CreatedAt)
	return mapError(err)
}
func (s *Store) PendingEffects(ctx context.Context, limit int) ([]domain.Effect, error) {
	if limit <= 0 || limit > 1000 {
		return nil, domain.ErrInvalidRequest
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,run_id,coalesce(attempt_id,''),kind,idempotency_key,state,payload,created_at FROM effects WHERE state='pending' ORDER BY created_at,id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Effect{}
	for rows.Next() {
		var e domain.Effect
		if err := rows.Scan(&e.ID, &e.RunID, &e.AttemptID, &e.Kind, &e.Key, &e.State, &e.Payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
