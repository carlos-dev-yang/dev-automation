package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadReobservationGrant(ctx context.Context, run domain.RunID, kind, commandID string) (domain.ReobservationGrant, error) {
	var r domain.ReobservationGrant
	if !domain.ValidObservationKind(kind) {
		return r, domain.ErrInvalidRequest
	}
	var raw string
	if err := t.tx.QueryRowContext(ctx, `SELECT payload FROM events WHERE run_id=? AND kind='management.observation_granted' AND entity_id=? ORDER BY sequence LIMIT 1`, run, kind+":"+commandID).Scan(&raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if r.RunID != run || r.Kind != kind || r.Command.CommandID != commandID || !r.Command.Valid() || r.Actor == "" {
		return domain.ReobservationGrant{}, domain.ErrConflict
	}
	return r, nil
}
