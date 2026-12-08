package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadPreparationBlock(ctx context.Context, run domain.RunID, phase, batch string) (domain.PreparationBlock, error) {
	var block domain.PreparationBlock
	if phase != "activation" && phase != "recovery" {
		return block, domain.ErrInvalidRequest
	}
	var raw string
	err := t.tx.QueryRowContext(ctx, `SELECT payload FROM events WHERE run_id=? AND kind=? AND entity_id=? ORDER BY sequence DESC LIMIT 1`, run, "development."+phase+"_blocked", batch).Scan(&raw)
	if err != nil {
		return block, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &block); err != nil {
		return block, err
	}
	if block.BatchID != batch || block.Code == "" {
		return block, domain.ErrConflict
	}
	return block, nil
}
