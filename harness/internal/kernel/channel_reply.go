package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) insertChannelRejectionReply(ctx context.Context, tx ports.StateTx, receipt domain.ChannelReceptionReceipt, reply *chatReply) error {
	if receipt.Disposition != "rejected" || receipt.Update.Envelope == nil || !domain.ChannelReplyReason(receipt.Reason) {
		return nil
	}
	envelope := *receipt.Update.Envelope
	binding, err := tx.ReadChannelBinding(ctx, envelope.Identity)
	if err != nil {
		return err
	}
	if binding.Owner != receipt.Owner || !binding.Command.Enabled {
		return domain.ErrUnauthorized
	}
	var text string
	if reply != nil {
		if binding != reply.binding {
			return domain.ErrConflict
		}
		text = reply.message()
	}
	id := domain.ChannelReplyID(envelope.MessageKey())
	prior, err := tx.ReadChannelReply(ctx, id)
	if err == nil {
		if prior.SourceHash != envelope.Hash() || prior.Reason != receipt.Reason || prior.Binding.Owner != binding.Owner || prior.Binding.Command.ProjectID != binding.Command.ProjectID {
			return domain.ErrConflict
		}
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return tx.InsertChannelReply(ctx, domain.ChannelReply{Text: text, ID: id, AccountID: receipt.Update.AccountID, UpdateSequence: receipt.Update.Sequence, UpdateHash: receipt.UpdateHash, SourceMessageKey: envelope.MessageKey(), SourceHash: envelope.Hash(), Binding: binding, Reason: receipt.Reason, Version: 1, Status: "pending", CreatedAt: receipt.RecordedAt, UpdatedAt: receipt.RecordedAt})
}

func (s *Service) withChannelReply(ctx context.Context, actor, id string, apply func(ports.StateTx, *domain.ChannelReply) error) (domain.ChannelReply, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelReply{}, err
	}
	if id == "" {
		return domain.ChannelReply{}, domain.ErrInvalidRequest
	}
	var result domain.ChannelReply
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = tx.ReadChannelReply(ctx, id)
		if err != nil {
			return err
		}
		if result.Binding.Owner != actor {
			return domain.ErrUnauthorized
		}
		project, err := tx.ReadProject(ctx, result.Binding.Command.ProjectID)
		if err != nil {
			return err
		}
		if project.Owner != actor {
			return domain.ErrUnauthorized
		}
		if apply != nil {
			return apply(tx, &result)
		}
		return nil
	})
	if err != nil {
		return domain.ChannelReply{}, err
	}
	return result, nil
}

func (s *Service) saveChannelReply(ctx context.Context, tx ports.StateTx, r *domain.ChannelReply) error {
	expected := r.Version
	r.Version++
	r.UpdatedAt = s.now().UTC().UnixMilli()
	return tx.CASChannelReply(ctx, *r, expected)
}
func (s *Service) ReadChannelReply(ctx context.Context, actor, id string) (domain.ChannelReply, error) {
	return s.withChannelReply(ctx, actor, id, nil)
}

func (s *Service) ReadChannelReplyHistory(ctx context.Context, actor, id string) ([]domain.ChannelReply, error) {
	var result []domain.ChannelReply
	_, err := s.withChannelReply(ctx, actor, id, func(tx ports.StateTx, _ *domain.ChannelReply) error {
		var err error
		result, err = tx.ChannelReplyHistory(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) RecoverChannelReply(ctx context.Context, actor, id string, version int64) (domain.ChannelReply, error) {
	return s.withChannelReply(ctx, actor, id, func(tx ports.StateTx, r *domain.ChannelReply) error {
		if r.Version != version || r.Status != "sending" {
			return domain.ErrConflict
		}
		r.Status = "unknown"
		r.Observation = &domain.ChannelDeliveryObservation{ClaimID: r.ClaimID, Outcome: "unknown", FailureCode: "interrupted"}
		return s.saveChannelReply(ctx, tx, r)
	})
}

func (s *Service) CancelChannelReply(ctx context.Context, actor, id string, version int64) (domain.ChannelReply, error) {
	return s.withChannelReply(ctx, actor, id, func(tx ports.StateTx, r *domain.ChannelReply) error {
		if r.Version != version || r.Status != "pending" {
			return domain.ErrConflict
		}
		r.Status = "cancelled"
		return s.saveChannelReply(ctx, tx, r)
	})
}
func (s *Service) BeginChannelReply(ctx context.Context, actor, id string, version int64) (domain.ChannelReply, error) {
	return s.withChannelReply(ctx, actor, id, func(tx ports.StateTx, r *domain.ChannelReply) error {
		if r.Version != version || r.Status != "pending" {
			return domain.ErrConflict
		}
		binding, err := deliveryBinding(ctx, tx, r.Binding)
		if err != nil {
			return err
		}
		claim, err := newID()
		if err != nil {
			return err
		}
		r.Status, r.ClaimID, r.DispatchBindingRevision = "sending", claim, binding.Revision
		return s.saveChannelReply(ctx, tx, r)
	})
}
func (s *Service) RecordChannelReply(ctx context.Context, actor, id string, observation domain.ChannelDeliveryObservation) (domain.ChannelReply, error) {
	if !observation.Valid() {
		return domain.ChannelReply{}, domain.ErrInvalidRequest
	}
	return s.withChannelReply(ctx, actor, id, func(tx ports.StateTx, r *domain.ChannelReply) error {
		if r.ClaimID != observation.ClaimID {
			return domain.ErrConflict
		}
		if r.Observation != nil && *r.Observation == observation {
			return nil
		}
		if r.Status != "sending" && r.Status != "unknown" {
			return domain.ErrConflict
		}
		if r.Status == "unknown" && observation.Outcome == "unknown" {
			return nil
		}
		r.Status = observation.Outcome
		if observation.Outcome == "not_sent" {
			r.Status = "failed"
		}
		r.Observation = &observation
		return s.saveChannelReply(ctx, tx, r)
	})
}
