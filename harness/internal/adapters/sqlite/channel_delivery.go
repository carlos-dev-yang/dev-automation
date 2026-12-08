package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadChannelOrigin(ctx context.Context, id domain.RunID) (domain.ChannelIntakeReceipt, error) {
	var key string
	// Goal admission allocates one Run for one message. Refuse ambiguous data
	// instead of arbitrarily selecting a different conversation after corruption.
	if err := t.tx.QueryRowContext(ctx, `SELECT MIN(message_key) FROM channel_messages WHERE run_id=? AND kind='goal' HAVING count(*)=1`, id).Scan(&key); err != nil {
		return domain.ChannelIntakeReceipt{}, mapError(err)
	}
	return t.ReadChannelIntake(ctx, key)
}

func (t *transaction) ReadEventNotice(ctx context.Context, id domain.RunID, sequence int64) (domain.EventNotice, error) {
	var e domain.EventNotice
	err := t.tx.QueryRowContext(ctx, `SELECT sequence,run_id,kind,entity_id,created_at FROM events WHERE run_id=? AND sequence=?`, id, sequence).Scan(&e.Sequence, &e.RunID, &e.Kind, &e.EntityID, &e.CreatedAt)
	return e, mapError(err)
}

func (t *transaction) ReadChannelDelivery(ctx context.Context, id string) (domain.ChannelDelivery, error) {
	var d domain.ChannelDelivery
	var run domain.RunID
	var sequence, revision, version int64
	var origin, binding, status, hash, raw string
	err := t.tx.QueryRowContext(ctx, `SELECT run_id,event_sequence,origin_message_key,binding_key,binding_revision,version,status,content_hash,record_json FROM channel_deliveries WHERE id=?`, id).Scan(&run, &sequence, &origin, &binding, &revision, &version, &status, &hash, &raw)
	if err != nil {
		return d, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &d); err != nil {
		return d, err
	}
	if !d.Valid() || d.ID != id || d.Notice.Event.RunID != run || d.Notice.Event.Sequence != sequence || d.OriginMessageKey != origin || d.Binding.Command.Identity.Key() != binding || d.Binding.Revision != revision || d.Version != version || d.Status != status || d.ContentHash() != hash {
		return domain.ChannelDelivery{}, domain.ErrConflict
	}
	return d, nil
}

func (t *transaction) InsertChannelDelivery(ctx context.Context, d domain.ChannelDelivery) error {
	if !d.Valid() || d.Status != "pending" || d.Version != 1 {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(d)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_deliveries(id,run_id,event_sequence,origin_message_key,binding_key,binding_revision,version,status,content_hash,record_json) SELECT ?,?,?,?,?,?,?,?,?,? FROM events e JOIN channel_messages m ON m.run_id=e.run_id WHERE e.sequence=? AND e.run_id=? AND m.message_key=? AND m.kind='goal' AND m.binding_key=?`, d.ID, d.Notice.Event.RunID, d.Notice.Event.Sequence, d.OriginMessageKey, d.Binding.Command.Identity.Key(), d.Binding.Revision, d.Version, d.Status, d.ContentHash(), string(raw), d.Notice.Event.Sequence, d.Notice.Event.RunID, d.OriginMessageKey, d.Binding.Command.Identity.Key())
	if err := changed(result, mapError(err)); err != nil {
		return err
	}
	return t.insertDeliveryHistory(ctx, d, raw)
}

func (t *transaction) CASChannelDelivery(ctx context.Context, d domain.ChannelDelivery, expected int64) error {
	if !d.Valid() || d.Version != expected+1 {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(d)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE channel_deliveries SET version=?,status=?,record_json=? WHERE id=? AND version=? AND content_hash=?`, d.Version, d.Status, string(raw), d.ID, expected, d.ContentHash())
	if err := changed(result, mapError(err)); err != nil {
		return err
	}
	return t.insertDeliveryHistory(ctx, d, raw)
}

func (t *transaction) insertDeliveryHistory(ctx context.Context, d domain.ChannelDelivery, raw []byte) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO channel_delivery_history(delivery_id,version,record_json) VALUES(?,?,?)`, d.ID, d.Version, string(raw))
	return mapError(err)
}

func (t *transaction) ChannelDeliveryHistory(ctx context.Context, id string, after int64) ([]domain.ChannelDelivery, error) {
	rows, err := t.tx.QueryContext(ctx, `SELECT version,record_json FROM channel_delivery_history WHERE delivery_id=? AND version>? ORDER BY version LIMIT 100`, id, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.ChannelDelivery{}
	for rows.Next() {
		var version int64
		var raw string
		if err := rows.Scan(&version, &raw); err != nil {
			return nil, err
		}
		var d domain.ChannelDelivery
		if err := domain.DecodeStrict([]byte(raw), &d); err != nil {
			return nil, err
		}
		if !d.Valid() || d.ID != id || d.Version != version {
			return nil, domain.ErrConflict
		}
		result = append(result, d)
	}
	return result, rows.Err()
}
