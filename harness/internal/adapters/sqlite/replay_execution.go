package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanReplayExecution(row scanner) (domain.ReplayExecution, error) {
	var r domain.ReplayExecution
	var raw string
	if err := row.Scan(&raw); err != nil {
		return r, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) FindReplayExecution(ctx context.Context, plan, command string) (domain.ReplayExecution, error) {
	return scanReplayExecution(t.tx.QueryRowContext(ctx, "SELECT record_json FROM replay_executions WHERE plan_id=? AND command_id=?", plan, command))
}
func (t *transaction) ReadReplayExecution(ctx context.Context, id string) (domain.ReplayExecution, error) {
	return scanReplayExecution(t.tx.QueryRowContext(ctx, "SELECT record_json FROM replay_executions WHERE id=?", id))
}
func (t *transaction) InsertReplayExecution(ctx context.Context, r domain.ReplayExecution) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	if len(raw) > 4<<20 {
		return domain.ErrInvalidRequest
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO replay_executions(id,plan_id,command_id,parent_run_id,record_json) VALUES(?,?,?,?,?)", r.ID, r.Command.PlanID, r.Command.CommandID, r.Command.Parent.RunID, string(raw))
	return mapError(err)
}

func (t *transaction) ReadReplayResult(ctx context.Context, id string) (domain.ReplayResult, error) {
	var r domain.ReplayResult
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM replay_results WHERE execution_id=?", id).Scan(&raw); err != nil {
		return r, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) InsertReplayResult(ctx context.Context, r domain.ReplayResult) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	if len(raw) > 4<<20 {
		return domain.ErrInvalidRequest
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO replay_results(execution_id,record_json) VALUES(?,?)", r.ExecutionID, string(raw))
	return mapError(err)
}
