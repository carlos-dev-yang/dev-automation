package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// CollectChannelNotifications retires pending heads whose route has been
// disabled, and returns at most ten durable pending candidates. It grants no
// send right; BeginChannelDelivery must check current binding/version again.
func (s *Service) CollectChannelNotifications(ctx context.Context, actor, account string) ([]domain.ChannelDelivery, error) {
	if !(domain.ChannelNotificationCursor{AccountID: account, Owner: actor}).Valid() {
		return nil, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return nil, err
	}
	var result []domain.ChannelDelivery
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		cursor, err := tx.ReadChannelNotificationCursor(ctx, account)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if cursor.Owner != actor {
			return domain.ErrUnauthorized
		}
		ids, err := tx.PendingChannelNotificationIDs(ctx, actor, account)
		if err != nil {
			return err
		}
		for _, id := range ids {
			d, err := tx.ReadChannelDelivery(ctx, id)
			if err != nil {
				return err
			}
			if d.Status != "pending" || d.Binding.Owner != actor || d.Binding.Command.Identity.AccountID != account {
				return domain.ErrConflict
			}
			_, eligible, err := notificationRun(ctx, tx, actor, account, d.Notice.Event.RunID)
			if err != nil {
				return err
			}
			if !eligible {
				d.Status = "cancelled"
				if err := s.saveChannelDelivery(ctx, tx, &d); err != nil {
					return err
				}
				continue
			}
			result = append(result, d)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
