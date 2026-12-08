package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanReplayPlan(row scanner) (domain.ReplayPlan, error) {
	var p domain.ReplayPlan
	var raw string
	if err := row.Scan(&raw); err != nil {
		return p, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &p)
	return p, err
}
func (t *transaction) FindReplayPlan(ctx context.Context, project, command string) (domain.ReplayPlan, error) {
	return scanReplayPlan(t.tx.QueryRowContext(ctx, "SELECT record_json FROM replay_plans WHERE project_id=? AND command_id=?", project, command))
}
func (t *transaction) ReadReplayPlan(ctx context.Context, id string) (domain.ReplayPlan, error) {
	return scanReplayPlan(t.tx.QueryRowContext(ctx, "SELECT record_json FROM replay_plans WHERE id=?", id))
}
func (t *transaction) InsertReplayPlan(ctx context.Context, p domain.ReplayPlan) error {
	raw, err := domain.EncodeStrict(p)
	if err != nil {
		return err
	}
	if len(raw) > 1<<20 {
		return domain.ErrInvalidRequest
	}
	if _, err := t.tx.ExecContext(ctx, "INSERT INTO replay_plans(id,project_id,proposal_id,command_id,record_json) VALUES(?,?,?,?,?)", p.ID, p.ProjectID, p.Command.ProposalID, p.Command.CommandID, string(raw)); err != nil {
		return mapError(err)
	}
	for _, c := range p.Spec.Cases {
		if _, err := t.tx.ExecContext(ctx, "INSERT INTO replay_plan_cases(plan_id,case_id) VALUES(?,?)", p.ID, c.CaseID); err != nil {
			return mapError(err)
		}
	}
	return nil
}
