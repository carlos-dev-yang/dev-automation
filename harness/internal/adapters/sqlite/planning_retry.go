package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) FindPlanningRetry(ctx context.Context, id domain.RunID, command string) (domain.PlanRecord, error) {
	var revision int64
	if err := t.tx.QueryRowContext(ctx, "SELECT revision FROM planning_revisions WHERE run_id=? AND command_id=?", id, command).Scan(&revision); err != nil {
		return domain.PlanRecord{}, mapError(err)
	}
	return t.ReadPlan(ctx, id, revision)
}
func (t *transaction) CountPlanningRetries(ctx context.Context, id domain.RunID) (int, error) {
	var n int
	err := t.tx.QueryRowContext(ctx, "SELECT count(*) FROM planning_revisions WHERE run_id=?", id).Scan(&n)
	return n, mapError(err)
}
func (t *transaction) InsertPlanningRetry(ctx context.Context, id domain.RunID, command string, revision int64) error {
	_, err := t.tx.ExecContext(ctx, "INSERT INTO planning_revisions(run_id,command_id,revision) VALUES(?,?,?)", id, command, revision)
	return mapError(err)
}
