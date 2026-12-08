package kernel

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// MaterializeChannelNotifications projects one bounded metadata page into the
// existing delivery journal. It grants no send or Run execution authority.
func (s *Service) MaterializeChannelNotifications(ctx context.Context, actor, account string) (domain.ChannelNotificationResult, error) {
	initial := domain.ChannelNotificationCursor{AccountID: account, Owner: actor}
	if !initial.Valid() {
		return domain.ChannelNotificationResult{}, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelNotificationResult{}, err
	}
	var result domain.ChannelNotificationResult
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		cursor, err := tx.ReadChannelNotificationCursor(ctx, account)
		if errors.Is(err, domain.ErrNotFound) {
			cursor = initial
		} else if err != nil {
			return err
		}
		if cursor.Owner != actor {
			return domain.ErrUnauthorized
		}
		events, err := tx.EventMetadataPage(ctx, cursor.LastSequence)
		if err != nil {
			return err
		}
		result = domain.ChannelNotificationResult{Cursor: cursor, Scanned: len(events)}
		last := make(map[domain.RunID]int64)
		for _, event := range events {
			if domain.ChannelNoticeEvent(event.Kind) {
				last[event.RunID] = event.Sequence
			}
		}
		for _, event := range events {
			if last[event.RunID] != event.Sequence {
				continue
			}
			id, err := s.materializeChannelNotice(ctx, tx, actor, account, event)
			if err != nil {
				return err
			}
			if id != "" {
				result.Prepared = append(result.Prepared, id)
			}
		}
		if len(events) == 0 {
			return nil
		}
		cursor.Version++
		cursor.LastSequence = events[len(events)-1].Sequence
		if err := tx.CASChannelNotificationCursor(ctx, cursor, result.Cursor.Version); err != nil {
			return err
		}
		result.Cursor = cursor
		return nil
	})
	if err != nil {
		return domain.ChannelNotificationResult{}, err
	}
	return result, nil
}

func notificationRun(ctx context.Context, tx ports.StateTx, actor, account string, id domain.RunID) (domain.Run, bool, error) {
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return domain.Run{}, false, err
	}
	if run.Request.Actor != actor {
		return run, false, nil
	}
	origin, err := tx.ReadChannelOrigin(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return run, false, nil
	}
	if err != nil {
		return run, false, err
	}
	if origin.Binding.Owner != actor || origin.Binding.Command.Identity.AccountID != account || origin.Binding.Command.ProjectID != run.Request.ProjectID {
		return run, false, nil
	}
	_, err = deliveryBinding(ctx, tx, origin.Binding)
	if errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrNotFound) {
		return run, false, nil
	}
	return run, err == nil, err
}

func (s *Service) materializeChannelNotice(ctx context.Context, tx ports.StateTx, actor, account string, event domain.EventNotice) (string, error) {
	run, eligible, err := notificationRun(ctx, tx, actor, account, event.RunID)
	if err != nil || !eligible {
		return "", err
	}
	notice, err := makeChannelNotice(ctx, tx, run, event)
	if err != nil {
		return "", err
	}
	if event.Kind == "decision.opened" && (notice.DecisionStatus != "open" || run.CancelRequested || run.Status == domain.RunDone || run.Status == domain.RunFailed || run.Status == domain.RunCancelled) {
		return "", nil
	}
	head, err := tx.ReadChannelNotificationHead(ctx, run.ID)
	if errors.Is(err, domain.ErrNotFound) {
		head = domain.ChannelNotificationHead{RunID: run.ID}
	} else if err != nil {
		return "", err
	}
	var prior domain.ChannelDelivery
	if head.Version > 0 {
		prior, err = tx.ReadChannelDelivery(ctx, head.DeliveryID)
		if err != nil {
			return "", err
		}
		if prior.Notice.StateHash() == notice.StateHash() {
			return "", nil
		}
	}
	delivery, err := s.prepareChannelDelivery(ctx, tx, actor, run.ID, event.Sequence)
	if err != nil {
		return "", err
	}
	if delivery.ID == head.DeliveryID {
		return "", nil
	}
	if prior.Status == "pending" {
		prior.Status = "cancelled"
		if err := s.saveChannelDelivery(ctx, tx, &prior); err != nil {
			return "", err
		}
	}
	head.DeliveryID, head.Version = delivery.ID, head.Version+1
	if err := tx.CASChannelNotificationHead(ctx, head, head.Version-1); err != nil {
		return "", err
	}
	if delivery.Status == "pending" {
		return delivery.ID, nil
	}
	return "", nil
}
