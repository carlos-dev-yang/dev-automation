package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) CurrentChannelDecision(ctx context.Context, run domain.RunID, revision int64) (domain.Decision, error) {
	var id string
	err := t.tx.QueryRowContext(ctx, `SELECT d.id FROM decisions d JOIN attempts a ON a.id=d.attempt_id JOIN steps s ON s.id=d.step_id AND s.id=a.step_id WHERE d.run_id=? AND d.plan_revision=? AND d.status='open' AND a.run_id=d.run_id AND a.plan_revision=d.plan_revision AND s.plan_revision=d.plan_revision AND ((a.batch_id='' AND s.current_attempt_id=a.id) OR (a.batch_id<>'' AND s.current_batch_id=a.batch_id)) ORDER BY d.id LIMIT 1`, run, revision).Scan(&id)
	if err != nil {
		return domain.Decision{}, mapError(err)
	}
	return t.ReadDecision(ctx, id)
}

// Only current automatically materialized heads are candidates. Manually
// prepared deliveries remain under their explicit dispatch authority.
func (t *transaction) PendingChannelNotificationIDs(ctx context.Context, actor, account string) ([]string, error) {
	rows, err := t.tx.QueryContext(ctx, `SELECT d.id FROM channel_notification_heads h JOIN channel_deliveries d ON d.id=h.delivery_id WHERE d.status='pending' AND json_extract(d.record_json,'$.binding.owner')=? AND json_extract(d.record_json,'$.binding.command.identity.account_id')=? ORDER BY d.event_sequence LIMIT 10`, actor, account)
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

func (t *transaction) EventMetadataPage(ctx context.Context, after int64) ([]domain.EventNotice, error) {
	rows, err := t.tx.QueryContext(ctx, `SELECT sequence,run_id,kind,entity_id,created_at FROM events WHERE sequence>? ORDER BY sequence LIMIT 100`, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []domain.EventNotice{}
	for rows.Next() {
		var e domain.EventNotice
		if err := rows.Scan(&e.Sequence, &e.RunID, &e.Kind, &e.EntityID, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (t *transaction) ReadChannelNotificationCursor(ctx context.Context, account string) (domain.ChannelNotificationCursor, error) {
	c := domain.ChannelNotificationCursor{AccountID: account}
	err := t.tx.QueryRowContext(ctx, `SELECT owner,version,last_sequence FROM channel_notification_cursors WHERE account_id=?`, account).Scan(&c.Owner, &c.Version, &c.LastSequence)
	if err != nil {
		return domain.ChannelNotificationCursor{}, mapError(err)
	}
	if !c.Valid() || c.Version == 0 {
		return domain.ChannelNotificationCursor{}, domain.ErrConflict
	}
	return c, nil
}

func (t *transaction) CASChannelNotificationCursor(ctx context.Context, c domain.ChannelNotificationCursor, expected int64) error {
	if !c.Valid() || c.Version != expected+1 {
		return domain.ErrInvalidRequest
	}
	if expected == 0 {
		result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_notification_cursors(account_id,owner,version,last_sequence) SELECT ?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM channel_notification_cursors WHERE account_id=?)`, c.AccountID, c.Owner, c.Version, c.LastSequence, c.AccountID)
		return changed(result, mapError(err))
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE channel_notification_cursors SET version=?,last_sequence=? WHERE account_id=? AND owner=? AND version=?`, c.Version, c.LastSequence, c.AccountID, c.Owner, expected)
	return changed(result, mapError(err))
}

func (t *transaction) ReadChannelNotificationHead(ctx context.Context, id domain.RunID) (domain.ChannelNotificationHead, error) {
	h := domain.ChannelNotificationHead{RunID: id}
	err := t.tx.QueryRowContext(ctx, `SELECT delivery_id,version FROM channel_notification_heads WHERE run_id=?`, id).Scan(&h.DeliveryID, &h.Version)
	if err != nil {
		return domain.ChannelNotificationHead{}, mapError(err)
	}
	if !h.Valid() {
		return domain.ChannelNotificationHead{}, domain.ErrConflict
	}
	return h, nil
}

func (t *transaction) CASChannelNotificationHead(ctx context.Context, h domain.ChannelNotificationHead, expected int64) error {
	if !h.Valid() || h.Version != expected+1 {
		return domain.ErrInvalidRequest
	}
	if expected == 0 {
		result, err := t.tx.ExecContext(ctx, `INSERT INTO channel_notification_heads(run_id,delivery_id,version) SELECT ?,?,? WHERE NOT EXISTS(SELECT 1 FROM channel_notification_heads WHERE run_id=?) AND EXISTS(SELECT 1 FROM channel_deliveries WHERE id=? AND run_id=?)`, h.RunID, h.DeliveryID, h.Version, h.RunID, h.DeliveryID, h.RunID)
		return changed(result, mapError(err))
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE channel_notification_heads SET delivery_id=?,version=? WHERE run_id=? AND version=? AND EXISTS(SELECT 1 FROM channel_deliveries WHERE id=? AND run_id=?)`, h.DeliveryID, h.Version, h.RunID, expected, h.DeliveryID, h.RunID)
	return changed(result, mapError(err))
}
