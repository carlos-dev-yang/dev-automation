package sqlite

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadRemoteActionEffect(ctx context.Context, id domain.RunID, kind string) (domain.Effect, error) {
	var effect domain.EffectID
	err := mapError(t.tx.QueryRowContext(ctx, "SELECT effect_id FROM remote_retries WHERE run_id=? AND kind=? ORDER BY attempt DESC LIMIT 1", id, kind).Scan(&effect))
	if errors.Is(err, domain.ErrNotFound) {
		return t.ReadEffectByKey(ctx, kind+":"+string(id))
	}
	if err != nil {
		return domain.Effect{}, err
	}
	return t.ReadEffect(ctx, effect)
}
func (t *transaction) RemoteRetries(ctx context.Context, id domain.RunID) ([]domain.RemoteRetryReceipt, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT record_json FROM remote_retries WHERE run_id=? ORDER BY kind,attempt", id)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	result := []domain.RemoteRetryReceipt{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var r domain.RemoteRetryReceipt
		if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
func (t *transaction) InsertRemoteRetry(ctx context.Context, r domain.RemoteRetryReceipt) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO remote_retries(run_id,kind,command_id,effect_id,attempt,record_json) VALUES(?,?,?,?,?,?)", r.RunID, r.Command.Kind, r.Command.CommandID, r.EffectID, r.Attempt, string(raw))
	return mapError(err)
}
