package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanChannelBinding(row scanner, key string) (domain.ChannelBindingRecord, error) {
	var r domain.ChannelBindingRecord
	var raw, command, project string
	var revision int64
	if err := row.Scan(&revision, &command, &project, &raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if !r.Valid() || r.Command.Identity.Key() != key || r.Revision != revision || r.Command.CommandID != command || r.Command.ProjectID != project {
		return domain.ChannelBindingRecord{}, domain.ErrConflict
	}
	return r, nil
}
func (t *transaction) ReadChannelBinding(ctx context.Context, identity domain.ChannelIdentity) (domain.ChannelBindingRecord, error) {
	if !identity.Valid() {
		return domain.ChannelBindingRecord{}, domain.ErrInvalidRequest
	}
	return scanChannelBinding(t.tx.QueryRowContext(ctx, `SELECT revision,command_id,project_id,record_json FROM channel_bindings WHERE binding_key=? ORDER BY revision DESC LIMIT 1`, identity.Key()), identity.Key())
}
func (t *transaction) FindChannelBindingCommand(ctx context.Context, identity domain.ChannelIdentity, command string) (domain.ChannelBindingRecord, error) {
	if !identity.Valid() || command == "" {
		return domain.ChannelBindingRecord{}, domain.ErrInvalidRequest
	}
	return scanChannelBinding(t.tx.QueryRowContext(ctx, `SELECT revision,command_id,project_id,record_json FROM channel_bindings WHERE binding_key=? AND command_id=?`, identity.Key(), command), identity.Key())
}
func (t *transaction) InsertChannelBinding(ctx context.Context, r domain.ChannelBindingRecord) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	c := r.Command
	result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_bindings(binding_key,revision,command_id,project_id,record_json) SELECT ?,?,?,?,? WHERE COALESCE((SELECT MAX(revision) FROM channel_bindings WHERE binding_key=?),0)=?`, c.Identity.Key(), r.Revision, c.CommandID, c.ProjectID, string(raw), c.Identity.Key(), c.ExpectedRevision)
	return changed(result, mapError(err))
}
func (t *transaction) ReadChannelIntake(ctx context.Context, key string) (domain.ChannelIntakeReceipt, error) {
	var r domain.ChannelIntakeReceipt
	var kind, raw, binding, run string
	var revision int64
	if err := t.tx.QueryRowContext(ctx, `SELECT kind,binding_key,binding_revision,run_id,record_json FROM channel_messages WHERE message_key=?`, key).Scan(&kind, &binding, &revision, &run, &raw); err != nil {
		return r, mapError(err)
	}
	if kind != "goal" {
		return r, domain.ErrConflict
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if !r.Valid() || r.Request.Envelope.MessageKey() != key || r.Binding.Command.Identity.Key() != binding || r.Binding.Revision != revision || string(r.RunID) != run {
		return domain.ChannelIntakeReceipt{}, domain.ErrConflict
	}
	return r, nil
}
func (t *transaction) InsertChannelIntake(ctx context.Context, r domain.ChannelIntakeReceipt) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_messages(message_key,kind,binding_key,binding_revision,run_id,record_json) SELECT ?,'goal',?,?,?,? FROM intakes WHERE run_id=? AND input_hash=?`, r.Request.Envelope.MessageKey(), r.Binding.Command.Identity.Key(), r.Binding.Revision, r.RunID, string(raw), r.RunID, r.IntakeHash)
	return changed(result, mapError(err))
}
