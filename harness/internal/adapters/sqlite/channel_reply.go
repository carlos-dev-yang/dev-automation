package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) PendingChannelReplyIDs(ctx context.Context, actor, account string) ([]string, error) {
	rows, err := t.tx.QueryContext(ctx, `SELECT id FROM channel_replies WHERE owner=? AND account_id=? AND status='pending' ORDER BY json_extract(record_json,'$.created_at'),id LIMIT 10`, actor, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (t *transaction) ReadChannelReply(ctx context.Context, id string) (domain.ChannelReply, error) {
	var r domain.ChannelReply
	var account, source, binding, owner, status, hash, raw string
	var sequence, revision, version int64
	err := t.tx.QueryRowContext(ctx, `SELECT account_id,update_sequence,source_message_key,binding_key,binding_revision,owner,version,status,content_hash,record_json FROM channel_replies WHERE id=?`, id).Scan(&account, &sequence, &source, &binding, &revision, &owner, &version, &status, &hash, &raw)
	if err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if !r.Valid() || r.ID != id || r.AccountID != account || r.UpdateSequence != sequence || r.SourceMessageKey != source || r.Binding.Command.Identity.Key() != binding || r.Binding.Revision != revision || r.Binding.Owner != owner || r.Version != version || r.Status != status || r.ContentHash() != hash {
		return domain.ChannelReply{}, domain.ErrConflict
	}
	return r, nil
}

func (t *transaction) InsertChannelReply(ctx context.Context, r domain.ChannelReply) error {
	if !r.Valid() || r.Status != "pending" || r.Version != 1 {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_replies(id,account_id,update_sequence,source_message_key,binding_key,binding_revision,owner,version,status,content_hash,record_json) SELECT ?,?,?,?,?,?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM channel_receptions WHERE account_id=? AND update_sequence=? AND source_message_key=? AND owner=? AND update_hash=? AND disposition='rejected' AND json_extract(record_json,'$.reason')=?)`, r.ID, r.AccountID, r.UpdateSequence, r.SourceMessageKey, r.Binding.Command.Identity.Key(), r.Binding.Revision, r.Binding.Owner, r.Version, r.Status, r.ContentHash(), string(raw), r.AccountID, r.UpdateSequence, r.SourceMessageKey, r.Binding.Owner, r.UpdateHash, r.Reason)
	if err := changed(result, mapError(err)); err != nil {
		return err
	}
	return t.insertReplyHistory(ctx, r, raw)
}

func (t *transaction) CASChannelReply(ctx context.Context, r domain.ChannelReply, expected int64) error {
	if !r.Valid() || r.Version != expected+1 {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE channel_replies SET version=?,status=?,record_json=? WHERE id=? AND version=? AND content_hash=?`, r.Version, r.Status, string(raw), r.ID, expected, r.ContentHash())
	if err := changed(result, mapError(err)); err != nil {
		return err
	}
	return t.insertReplyHistory(ctx, r, raw)
}

func (t *transaction) insertReplyHistory(ctx context.Context, r domain.ChannelReply, raw []byte) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO channel_reply_history(reply_id,version,record_json) VALUES(?,?,?)`, r.ID, r.Version, string(raw))
	return mapError(err)
}

func (t *transaction) ChannelReplyHistory(ctx context.Context, id string) ([]domain.ChannelReply, error) {
	rows, err := t.tx.QueryContext(ctx, `SELECT version,record_json FROM channel_reply_history WHERE reply_id=? ORDER BY version LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.ChannelReply{}
	for rows.Next() {
		var version int64
		var raw string
		if err := rows.Scan(&version, &raw); err != nil {
			return nil, err
		}
		var r domain.ChannelReply
		if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
			return nil, err
		}
		if !r.Valid() || r.ID != id || r.Version != version {
			return nil, domain.ErrConflict
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// SentChatSource resolves only an observed outbound message in the same binding.
func (t *transaction) SentChatSource(ctx context.Context, b domain.ChannelBindingRecord, external string) (string, error) {
	var id string
	err := t.tx.QueryRowContext(ctx, `SELECT min(id) FROM channel_replies WHERE binding_key=? AND binding_revision=? AND owner=? AND status='sent' AND json_extract(record_json,'$.observation.external_message_id')=? HAVING count(*)=1`, b.Command.Identity.Key(), b.Revision, b.Owner, external).Scan(&id)
	if err != nil {
		return "", mapError(err)
	}
	r, err := t.ReadChannelReply(ctx, id)
	if err != nil {
		return "", err
	}
	if r.Reason != "chat" || r.Binding != b || r.Observation == nil || r.Observation.ExternalMessageID != external || r.Observation.Outcome != "sent" {
		return "", domain.ErrConflict
	}
	return r.SourceMessageKey, nil
}
