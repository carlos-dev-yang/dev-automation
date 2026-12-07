package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadModelTimeBudget(ctx context.Context, id domain.RunID) (domain.Budget, error) {
	return scanBudget(t.tx.QueryRowContext(ctx, "SELECT model_time_limit,model_time_spent,model_time_reserved,model_time_gate_reserve FROM budgets WHERE run_id=?", id))
}
func (t *transaction) WriteModelTimeBudget(ctx context.Context, id domain.RunID, b domain.Budget) error {
	result, err := t.tx.ExecContext(ctx, "UPDATE budgets SET model_time_limit=?,model_time_spent=?,model_time_reserved=?,model_time_gate_reserve=? WHERE run_id=?", b.Limit, b.Spent, b.Reserved, b.GateReserve, id)
	return changed(result, err)
}
