package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadChannelControl(ctx context.Context, key string) (domain.ChannelControlReceipt, error) {
	var r domain.ChannelControlReceipt
	var kind, raw, binding, run string
	var revision int64
	if err := t.tx.QueryRowContext(ctx, `SELECT kind,binding_key,binding_revision,run_id,record_json FROM channel_messages WHERE message_key=?`, key).Scan(&kind, &binding, &revision, &run, &raw); err != nil {
		return r, mapError(err)
	}
	if kind != "control" {
		return r, domain.ErrConflict
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if !r.Valid() || r.Request.Envelope.MessageKey() != key || r.Binding.Command.Identity.Key() != binding || r.Binding.Revision != revision || string(r.RunID) != run {
		return domain.ChannelControlReceipt{}, domain.ErrConflict
	}
	return r, nil
}
func (t *transaction) InsertChannelControl(ctx context.Context, r domain.ChannelControlReceipt) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_messages(message_key,kind,binding_key,binding_revision,run_id,record_json) SELECT ?,'control',?,?,?,? FROM runs WHERE id=? AND version=? AND status=?`, r.Request.Envelope.MessageKey(), r.Binding.Command.Identity.Key(), r.Binding.Revision, r.RunID, string(raw), r.RunID, r.ResultVersion, r.ResultStatus)
	return changed(result, mapError(err))
}
