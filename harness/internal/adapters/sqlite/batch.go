package sqlite

import (
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) InsertBatch(ctx context.Context, b domain.EvaluationBatch) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO evaluation_batches(id,run_id,step_id,version,status,batch_json) VALUES(?,?,?,?,?,?)`, b.ID, b.RunID, b.StepID, b.Version, b.Status, string(raw))
	return mapError(err)
}
func scanBatch(row scanner) (domain.EvaluationBatch, error) {
	var b domain.EvaluationBatch
	var raw string
	if err := row.Scan(&raw); err != nil {
		return b, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &b)
	return b, err
}
func (t *transaction) ReadBatch(ctx context.Context, id string) (domain.EvaluationBatch, error) {
	return scanBatch(t.tx.QueryRowContext(ctx, `SELECT batch_json FROM evaluation_batches WHERE id=?`, id))
}
func (s *Store) ReadBatch(ctx context.Context, id string) (domain.EvaluationBatch, error) {
	return scanBatch(s.db.QueryRowContext(ctx, `SELECT batch_json FROM evaluation_batches WHERE id=?`, id))
}
func (t *transaction) CASBatch(ctx context.Context, b domain.EvaluationBatch, expected int64) error {
	b.Version = expected + 1
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	r, err := t.tx.ExecContext(ctx, `UPDATE evaluation_batches SET version=?,status=?,batch_json=? WHERE id=? AND version=?`, b.Version, b.Status, string(raw), b.ID, expected)
	return changed(r, err)
}
