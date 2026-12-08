package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) CollectChannelReplies(ctx context.Context, actor, account string) ([]domain.ChannelReply, error) {
	if !(domain.ChannelCursor{Owner: actor, AccountID: account}).Valid() {
		return nil, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return nil, err
	}
	var result []domain.ChannelReply
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		if _, err := channelCursor(ctx, tx, actor, account); err != nil {
			return err
		}
		ids, err := tx.PendingChannelReplyIDs(ctx, actor, account)
		if err != nil {
			return err
		}
		for _, id := range ids {
			r, err := tx.ReadChannelReply(ctx, id)
			if err != nil {
				return err
			}
			if r.Status != "pending" || r.Binding.Owner != actor || r.AccountID != account {
				return domain.ErrConflict
			}
			_, err = deliveryBinding(ctx, tx, r.Binding)
			if errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrNotFound) {
				r.Status = "cancelled"
				if err := s.saveChannelReply(ctx, tx, &r); err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			result = append(result, r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
