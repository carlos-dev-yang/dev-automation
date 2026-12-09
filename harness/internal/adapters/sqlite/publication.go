package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanPublication(row scanner) (domain.Publication, error) {
	var p domain.Publication
	var raw string
	if err := row.Scan(&raw); err != nil {
		return p, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &p)
	return p, err
}
func (t *transaction) ReadPublication(ctx context.Context, id string) (domain.Publication, error) {
	return scanPublication(t.tx.QueryRowContext(ctx, "SELECT record_json FROM publications WHERE id=?", id))
}
func (t *transaction) FindPublication(ctx context.Context, id domain.RunID, command string) (domain.Publication, error) {
	return scanPublication(t.tx.QueryRowContext(ctx, "SELECT record_json FROM publications WHERE run_id=? AND command_id=?", id, command))
}
func (t *transaction) InsertPublication(ctx context.Context, p domain.Publication) error {
	raw, err := domain.EncodeStrict(p)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO publications(id,run_id,command_id,record_json) VALUES(?,?,?,?)", p.ID, p.Command.ImprovementRunID, p.Command.CommandID, string(raw))
	return mapError(err)
}
