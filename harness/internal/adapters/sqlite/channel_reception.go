package sqlite

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ChannelMessageRejected(ctx context.Context, key string) (bool, error) {
	var exists int
	err := mapError(t.tx.QueryRowContext(ctx, `SELECT 1 FROM channel_receptions WHERE source_message_key=? AND disposition='rejected' LIMIT 1`, key).Scan(&exists))
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (t *transaction) ReadChannelCursor(ctx context.Context, account string) (domain.ChannelCursor, error) {
	c := domain.ChannelCursor{AccountID: account}
	if err := t.tx.QueryRowContext(ctx, `SELECT owner,version,next_offset,last_update_at FROM channel_cursors WHERE account_id=?`, account).Scan(&c.Owner, &c.Version, &c.NextOffset, &c.LastUpdateAt); err != nil {
		return domain.ChannelCursor{}, mapError(err)
	}
	if !c.Valid() || c.Version == 0 {
		return domain.ChannelCursor{}, domain.ErrConflict
	}
	return c, nil
}

func (t *transaction) CASChannelCursor(ctx context.Context, c domain.ChannelCursor, expected int64) error {
	if !c.Valid() || c.Version != expected+1 {
		return domain.ErrInvalidRequest
	}
	if expected == 0 {
		result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_cursors(account_id,owner,version,next_offset,last_update_at) SELECT ?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM channel_cursors WHERE account_id=?)`, c.AccountID, c.Owner, c.Version, c.NextOffset, c.LastUpdateAt, c.AccountID)
		return changed(result, mapError(err))
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE channel_cursors SET version=?,next_offset=?,last_update_at=? WHERE account_id=? AND owner=? AND version=?`, c.Version, c.NextOffset, c.LastUpdateAt, c.AccountID, c.Owner, expected)
	return changed(result, mapError(err))
}

func (t *transaction) ReadChannelReception(ctx context.Context, account string, sequence int64) (domain.ChannelReceptionReceipt, error) {
	var r domain.ChannelReceptionReceipt
	var owner, hash, disposition, run, key, source, raw string
	err := t.tx.QueryRowContext(ctx, `SELECT owner,update_hash,disposition,COALESCE(run_id,''),COALESCE(message_key,''),source_message_key,record_json FROM channel_receptions WHERE account_id=? AND update_sequence=?`, account, sequence).Scan(&owner, &hash, &disposition, &run, &key, &source, &raw)
	if err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if !r.Valid() || r.Update.AccountID != account || r.Update.Sequence != sequence || r.Owner != owner || r.UpdateHash != hash || r.Disposition != disposition || string(r.RunID) != run || r.MessageKey != key || r.SourceMessageKey() != source {
		return domain.ChannelReceptionReceipt{}, domain.ErrConflict
	}
	return r, nil
}

func (t *transaction) InsertChannelReception(ctx context.Context, r domain.ChannelReceptionReceipt) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_receptions(account_id,update_sequence,owner,update_hash,disposition,run_id,message_key,source_message_key,record_json) SELECT ?,?,?,?,?,NULLIF(?,''),NULLIF(?,''),?,? WHERE EXISTS(SELECT 1 FROM channel_cursors WHERE account_id=? AND owner=?) AND (?='rejected' OR EXISTS(SELECT 1 FROM channel_messages WHERE message_key=? AND run_id=?))`, r.Update.AccountID, r.Update.Sequence, r.Owner, r.UpdateHash, r.Disposition, r.RunID, r.MessageKey, r.SourceMessageKey(), string(raw), r.Update.AccountID, r.Owner, r.Disposition, r.MessageKey, r.RunID)
	return changed(result, mapError(err))
}
