package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) FindDevelopmentActivation(ctx context.Context, id domain.RunID, command string) (domain.DevelopmentActivation, error) {
	var result domain.DevelopmentActivation
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM development_activations WHERE run_id=? AND command_id=?", id, command).Scan(&raw); err != nil {
		return result, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &result)
	return result, err
}
func (t *transaction) InsertDevelopmentActivation(ctx context.Context, r domain.DevelopmentActivation) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO development_activations(run_id,command_id,previous_revision,record_json) VALUES(?,?,?,?)", r.RunID, r.Command.CommandID, r.PreviousRevision, string(raw))
	return mapError(err)
}
