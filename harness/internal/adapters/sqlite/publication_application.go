package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadPublicationApplication(ctx context.Context, id, kind, command string) (string, error) {
	var raw string
	err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM publication_applications WHERE publication_id=? AND kind=? AND command_id=?", id, kind, command).Scan(&raw)
	return raw, mapError(err)
}
func (t *transaction) InsertPublicationApplication(ctx context.Context, id, kind, command, raw string) error {
	_, err := t.tx.ExecContext(ctx, "INSERT INTO publication_applications(publication_id,kind,command_id,record_json) VALUES(?,?,?,?)", id, kind, command, raw)
	return mapError(err)
}

// Called in the same transaction as revision/Run CAS; no public intake update.
func (t *transaction) ReplaceRunSources(ctx context.Context, id domain.RunID, version int64, sources []domain.TrustSourceRef) error {
	raw, err := domain.EncodeStrict(sources)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, "UPDATE runs SET trust_sources_json=? WHERE id=? AND version=?", string(raw), id, version)
	return changed(result, err)
}
