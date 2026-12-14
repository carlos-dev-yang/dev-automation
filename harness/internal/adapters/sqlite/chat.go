package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadChat(ctx context.Context, id string) (domain.ChatTurn, error) {
	var v domain.ChatTurn
	var raw []byte
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM chat_turns WHERE id=?", id).Scan(&raw); err != nil {
		return v, mapError(err)
	}
	err := domain.DecodeStrict(raw, &v)
	return v, err
}
func (t *transaction) WriteChat(ctx context.Context, v domain.ChatTurn, expected int64) error {
	raw, err := domain.EncodeStrict(v)
	if err != nil {
		return err
	}
	if expected == 0 {
		return changed(t.tx.ExecContext(ctx, "INSERT INTO chat_turns(id,version,record_json) VALUES(?,1,?)", v.Binding.ID, string(raw)))
	}
	return changed(t.tx.ExecContext(ctx, "UPDATE chat_turns SET version=version+1,record_json=? WHERE id=? AND version=?", string(raw), v.Binding.ID, expected))
}

// RecordHostTiming updates only a pending reservation. A frame does not
// consume a decision revision or grant permission to issue another call.
func (t *transaction) RecordHostTiming(ctx context.Context, id string, v domain.CallTimeline) error {
	raw, err := domain.EncodeStrict(v)
	if err != nil {
		return err
	}
	return changed(t.tx.ExecContext(ctx, `UPDATE chat_turns SET record_json=json_set(record_json,'$.call.timeline',json(?)) WHERE id=? AND version=1 AND json_extract(record_json,'$.status')='reserved'`, string(raw), id))
}
