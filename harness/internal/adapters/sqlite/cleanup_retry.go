package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) FindCleanupRetry(ctx context.Context, id domain.RunID, command string) (domain.CleanupRetryRecord, error) {
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM cleanup_retries WHERE run_id=? AND command_id=?", id, command).Scan(&raw); err != nil {
		return domain.CleanupRetryRecord{}, mapError(err)
	}
	var r domain.CleanupRetryRecord
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) InsertCleanupRetry(ctx context.Context, r domain.CleanupRetryRecord) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO cleanup_retries(run_id,command_id,record_json) VALUES(?,?,?)", r.RunID, r.Command.CommandID, string(raw))
	return mapError(err)
}
func (t *transaction) EffectsForRun(ctx context.Context, id domain.RunID) ([]domain.Effect, error) {
	rows, err := t.tx.QueryContext(ctx, effectSQL+" WHERE run_id=? ORDER BY created_at,id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Effect{}
	for rows.Next() {
		e, err := scanEffect(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
