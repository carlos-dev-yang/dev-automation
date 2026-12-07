package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadBudgetWait(ctx context.Context, id domain.RunID) (domain.BudgetWait, error) {
	var raw string
	err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM budget_waits WHERE run_id=?", id).Scan(&raw)
	if err != nil {
		return domain.BudgetWait{}, mapError(err)
	}
	var result domain.BudgetWait
	err = domain.DecodeStrict([]byte(raw), &result)
	return result, err
}
func (t *transaction) PutBudgetWait(ctx context.Context, w domain.BudgetWait) error {
	raw, err := domain.EncodeStrict(w)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO budget_waits(run_id,record_json) VALUES(?,?) ON CONFLICT(run_id) DO UPDATE SET record_json=excluded.record_json", w.RunID, string(raw))
	return err
}
func (t *transaction) DeleteBudgetWait(ctx context.Context, id domain.RunID) error {
	_, err := t.tx.ExecContext(ctx, "DELETE FROM budget_waits WHERE run_id=?", id)
	return err
}
