package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) BudgetChildren(ctx context.Context, id domain.RunID) ([]domain.RunID, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT id FROM runs WHERE parent_run_id=? ORDER BY id LIMIT 1001", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []domain.RunID{}
	for rows.Next() {
		var id domain.RunID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
