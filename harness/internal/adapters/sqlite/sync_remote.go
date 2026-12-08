package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadSyncRemote(ctx context.Context, project, id string) (domain.SyncRemote, error) {
	var raw string
	var r domain.SyncRemote
	if err := t.tx.QueryRowContext(ctx, `SELECT record_json FROM sync_remotes WHERE project_id=? AND remote_id=?`, project, id).Scan(&raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if r.Registration.ProjectID != project || r.Registration.ID != id || !r.Registration.Valid() || r.Owner == "" || r.PolicyVersion != "sync-v1" {
		return domain.SyncRemote{}, domain.ErrConflict
	}
	return r, nil
}
func (t *transaction) InsertSyncRemote(ctx context.Context, r domain.SyncRemote) error {
	if !r.Registration.Valid() || r.Owner == "" || r.PolicyVersion != "sync-v1" {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO sync_remotes(project_id,remote_id,record_json) VALUES(?,?,?)`, r.Registration.ProjectID, r.Registration.ID, string(raw))
	return mapError(err)
}
