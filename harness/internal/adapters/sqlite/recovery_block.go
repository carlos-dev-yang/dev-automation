package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadRecoveryBlock(ctx context.Context, run domain.RunID, batch string) (domain.RecoveryBlock, error) {
	var block domain.RecoveryBlock
	var raw string
	err := t.tx.QueryRowContext(ctx, `SELECT payload FROM events WHERE run_id=? AND kind='development.recovery_blocked' AND entity_id=? ORDER BY sequence DESC LIMIT 1`, run, batch).Scan(&raw)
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
