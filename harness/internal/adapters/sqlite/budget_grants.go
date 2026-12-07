package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) FindBudgetGrant(ctx context.Context, id domain.RunID, command string) (domain.BudgetGrantRecord, error) {
	var raw string
	err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM budget_grants WHERE run_id=? AND command_id=?", id, command).Scan(&raw)
	if err != nil {
		return domain.BudgetGrantRecord{}, mapError(err)
	}
	var result domain.BudgetGrantRecord
	err = domain.DecodeStrict([]byte(raw), &result)
	return result, err
}
func (t *transaction) InsertBudgetGrant(ctx context.Context, r domain.BudgetGrantRecord) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO budget_grants(run_id,command_id,version,record_json) VALUES(?,?,?,?)", r.RunID, r.Command.CommandID, r.Version, string(raw))
	return err
}
func (t *transaction) BudgetGrants(ctx context.Context, id domain.RunID) ([]domain.BudgetGrantRecord, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT record_json FROM budget_grants WHERE run_id=? ORDER BY version", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []domain.BudgetGrantRecord{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var r domain.BudgetGrantRecord
		if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}
