package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const finalizationSQL = `SELECT f.run_id,f.effect_id,f.policy_version,f.status,f.blocker,f.version,f.next_eligible_at,f.completed_at,a.id,a.hash,a.size FROM post_run_finalizations f JOIN artifacts a ON a.id=f.manifest_id WHERE f.run_id=?`

func scanFinalization(row scanner) (domain.Finalization, error) {
	var f domain.Finalization
	err := row.Scan(&f.RunID, &f.EffectID, &f.PolicyVersion, &f.Status, &f.Blocker, &f.Version, &f.NextEligibleAt, &f.CompletedAt, &f.Manifest.ID, &f.Manifest.Hash, &f.Manifest.Size)
	return f, mapError(err)
}
func (t *transaction) ReadFinalization(ctx context.Context, id domain.RunID) (domain.Finalization, error) {
	return scanFinalization(t.tx.QueryRowContext(ctx, finalizationSQL, id))
}
func (s *Store) ReadFinalization(ctx context.Context, id domain.RunID) (domain.Finalization, error) {
	return scanFinalization(s.db.QueryRowContext(ctx, finalizationSQL, id))
}
func (t *transaction) InsertFinalization(ctx context.Context, f domain.Finalization) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO post_run_finalizations(run_id,effect_id,policy_version,status,blocker,manifest_id) VALUES(?,?,?,?,?,?)`, f.RunID, f.EffectID, f.PolicyVersion, f.Status, f.Blocker, f.Manifest.ID)
	return mapError(err)
}
func (t *transaction) ReadCleanupPolicy(ctx context.Context, id domain.RunID) (string, error) {
	var value string
	err := t.tx.QueryRowContext(ctx, `SELECT cleanup_policy_version FROM runs WHERE id=?`, id).Scan(&value)
	return value, mapError(err)
}
func (t *transaction) HasUnsafeEffects(ctx context.Context, id domain.RunID) (bool, error) {
	var n int
	err := t.tx.QueryRowContext(ctx, `SELECT count(*) FROM effects WHERE run_id=? AND kind NOT IN ('start_attempt','stop_attempt','stop_run') AND (state IN ('executing','unknown') OR (kind='prepare_stable_view' AND state='failed'))`, id).Scan(&n)
	return n > 0, err
}
func (t *transaction) CancelPendingWorkEffects(ctx context.Context, id domain.RunID) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE effects SET state='cancelled' WHERE run_id=? AND kind IN ('start_attempt','stop_attempt','stop_run','run_check','advisory_check','sync','merge','create_pr','prepare_workspace','prepare_stable_view') AND state='pending'`, id)
	return err
}

func (t *transaction) CASFinalization(ctx context.Context, f domain.Finalization, expected int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE post_run_finalizations SET status=?,blocker=?,next_eligible_at=?,completed_at=?,version=version+1 WHERE run_id=? AND version=?`, f.Status, f.Blocker, f.NextEligibleAt, f.CompletedAt, f.RunID, expected)
	return changed(result, err)
}
