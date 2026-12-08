package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadProtectionObservation(ctx context.Context, q domain.ProtectionObservationQuery) (domain.ProtectionObservation, error) {
	var r domain.ProtectionObservation
	var raw string
	var sequence int64
	if !q.Valid() {
		return r, domain.ErrInvalidRequest
	}
	if err := t.tx.QueryRowContext(ctx, `SELECT sequence,record_json FROM protection_observations WHERE project_id=? AND remote_id=? AND command_id=?`, q.ProjectID, q.RemoteID, q.CommandID).Scan(&sequence, &raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if !r.Valid() || r.Command.ProjectID != q.ProjectID || r.Command.RemoteID != q.RemoteID || r.Command.CommandID != q.CommandID {
		return domain.ProtectionObservation{}, domain.ErrConflict
	}
	r.Sequence = sequence
	return r, nil
}
func (t *transaction) InsertProtectionObservation(ctx context.Context, r domain.ProtectionObservation) (int64, error) {
	if !r.Valid() {
		return 0, domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return 0, err
	}
	if len(raw) > 1<<20 {
		return 0, domain.ErrInvalidRequest
	}
	result, err := t.tx.ExecContext(ctx, `INSERT INTO protection_observations(project_id,remote_id,command_id,record_json) VALUES(?,?,?,?)`, r.Command.ProjectID, r.Command.RemoteID, r.Command.CommandID, string(raw))
	if err != nil {
		return 0, mapError(err)
	}
	return result.LastInsertId()
}
