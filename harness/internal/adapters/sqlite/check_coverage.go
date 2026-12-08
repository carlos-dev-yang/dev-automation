package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadCheckCoverage(ctx context.Context, id domain.RunID, command string) (domain.CheckCoverageReceipt, error) {
	var r domain.CheckCoverageReceipt
	var raw string
	var sequence int64
	if err := t.tx.QueryRowContext(ctx, "SELECT sequence,record_json FROM check_coverage_observations WHERE run_id=? AND command_id=?", id, command).Scan(&sequence, &raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if r.RunID != id || r.Command.CommandID != command || r.Scope != "policy_head_checks" || r.Command.Validate() != nil || !r.Policy.Valid() || r.RequirementsSatisfied != r.Satisfied() {
		return r, domain.ErrConflict
	}
	r.Sequence = sequence
	return r, nil
}
func (t *transaction) InsertCheckCoverage(ctx context.Context, r domain.CheckCoverageReceipt) (int64, error) {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return 0, err
	}
	result, err := t.tx.ExecContext(ctx, "INSERT INTO check_coverage_observations(run_id,command_id,record_json) VALUES(?,?,?)", r.RunID, r.Command.CommandID, string(raw))
	if err != nil {
		return 0, mapError(err)
	}
	return result.LastInsertId()
}
