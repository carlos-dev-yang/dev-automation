package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func channelCursor(ctx context.Context, tx ports.StateTx, actor, account string) (domain.ChannelCursor, error) {
	c, err := tx.ReadChannelCursor(ctx, account)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ChannelCursor{AccountID: account, Owner: actor}, nil
	}
	if err != nil {
		return domain.ChannelCursor{}, err
	}
	if c.Owner != actor {
		return domain.ChannelCursor{}, domain.ErrUnauthorized
	}
	return c, nil
}

func (s *Service) ReadChannelCursor(ctx context.Context, actor, account string) (domain.ChannelCursor, error) {
	c := domain.ChannelCursor{AccountID: account, Owner: actor}
	if !c.Valid() {
		return domain.ChannelCursor{}, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelCursor{}, err
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		c, err = channelCursor(ctx, tx, actor, account)
		return err
	})
	if err != nil {
		return domain.ChannelCursor{}, err
	}
	return c, nil
}

// RecordChannelReception acknowledges no external update. Accepted observations
// must resolve to the already persisted common intake/control receipt.
func (s *Service) RecordChannelReception(ctx context.Context, actor string, update domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error) {
	r, err := s.recordChannelReception(ctx, actor, update, false, nil)
	if errors.Is(err, domain.ErrNotFound) && naturalUpdate(update) && s.chatHost != nil {
		return s.channelChat(ctx, actor, update)
	}
	return r, err
}

// RejectUnadmittedChannelUpdate derives a refusal from current binding/grammar.
// Existing admission facts take precedence; known authorized commands cannot be
// silently discarded through this method.
func (s *Service) RejectUnadmittedChannelUpdate(ctx context.Context, actor string, update domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error) {
	return s.recordChannelReception(ctx, actor, update, true, nil)
}

func (s *Service) recordChannelReception(ctx context.Context, actor string, update domain.ChannelUpdate, allowReject bool, reply *chatReply) (domain.ChannelReceptionReceipt, error) {
	if !update.Valid() {
		return domain.ChannelReceptionReceipt{}, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelReceptionReceipt{}, err
	}
	var receipt domain.ChannelReceptionReceipt
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		cursor, err := channelCursor(ctx, tx, actor, update.AccountID)
		if err != nil {
			return err
		}
		prior, err := tx.ReadChannelReception(ctx, update.AccountID, update.Sequence)
		if err == nil {
			if prior.Owner != actor || prior.UpdateHash != update.Hash() {
				return domain.ErrConflict
			}
			receipt = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		receipt = domain.ChannelReceptionReceipt{Update: update, UpdateHash: update.Hash(), Owner: actor, RecordedAt: s.now().UnixMilli(), Disposition: "rejected"}
		if reply != nil {
			receipt.Reason = "chat"
		} else if update.Envelope != nil {
			if err := resolveChannelReception(ctx, tx, &receipt, allowReject); err != nil {
				return err
			}
		}
		if cursor.Version == 0 {
			cursor.Version = 1
			if err := tx.CASChannelCursor(ctx, cursor, 0); err != nil {
				return err
			}
		}
		if err := tx.InsertChannelReception(ctx, receipt); err != nil {
			return err
		}
		return s.insertChannelRejectionReply(ctx, tx, receipt, reply)
	})
	if err != nil {
		return domain.ChannelReceptionReceipt{}, err
	}
	return receipt, nil
}

func resolveChannelReception(ctx context.Context, tx ports.StateTx, receipt *domain.ChannelReceptionReceipt, allowReject bool) error {
	e := *receipt.Update.Envelope
	run, err := acceptedChannelMessage(ctx, tx, receipt.Owner, e)
	if err == nil {
		receipt.Disposition, receipt.RunID, receipt.MessageKey = "accepted", run, e.MessageKey()
		return nil
	}
	if !allowReject || !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	reason, err := channelRejectionReason(ctx, tx, receipt.Owner, e)
	if err != nil {
		return err
	}
	receipt.Reason = reason
	return nil
}

func channelRejectionReason(ctx context.Context, tx ports.StateTx, actor string, e domain.InboundEnvelope) (string, error) {
	binding, err := tx.ReadChannelBinding(ctx, e.Identity)
	if errors.Is(err, domain.ErrNotFound) {
		return "binding_unavailable", nil
	}
	if err != nil {
		return "", err
	}
	if binding.Owner != actor || !binding.Command.Enabled {
		return "binding_unavailable", nil
	}
	command, err := domain.ParseChannelCommand(e.Text)
	if errors.Is(err, domain.ErrUnsupported) {
		return "command_unavailable", nil
	}
	if errors.Is(err, domain.ErrInvalidRequest) {
		return "invalid_command", nil
	}
	if err != nil {
		return "", err
	}
	return channelTargetRejection(ctx, tx, actor, binding.Command.ProjectID, command)
}

func channelTargetRejection(ctx context.Context, tx ports.StateTx, actor, project string, command domain.ChannelCommand) (string, error) {
	if command.Action == "ask" || command.Action == "work" {
		return "", domain.ErrConflict
	}
	run, err := tx.ReadRun(ctx, command.RunID)
	if errors.Is(err, domain.ErrNotFound) {
		return "target_unavailable", nil
	}
	if err != nil {
		return "", err
	}
	if run.Request.Actor != actor || run.Request.ProjectID != project {
		return "target_unavailable", nil
	}
	if run.Version != command.RunVersion {
		return "stale_target", nil
	}
	if command.Action == "cancel" {
		return "", domain.ErrConflict
	}
	d, err := tx.ReadDecision(ctx, command.DecisionID)
	if errors.Is(err, domain.ErrNotFound) {
		return "target_unavailable", nil
	}
	if err != nil {
		return "", err
	}
	if d.RunID != run.ID {
		return "target_unavailable", nil
	}
	if run.CancelRequested || d.PlanRevision != run.PlanRevision || d.Status == "answered" && d.Answer != command.Answer {
		return "stale_target", nil
	}
	x, err := readExecution(ctx, tx, d.AttemptID)
	if err != nil {
		return "", err
	}
	if !x.current() {
		return "stale_target", nil
	}
	return "", domain.ErrConflict
}

func acceptedChannelMessage(ctx context.Context, tx ports.StateTx, actor string, envelope domain.InboundEnvelope) (domain.RunID, error) {
	goal, err := tx.ReadChannelIntake(ctx, envelope.MessageKey())
	if err == nil {
		if goal.Binding.Owner != actor {
			return "", domain.ErrUnauthorized
		}
		if goal.Request.Envelope.Hash() != envelope.Hash() {
			return "", domain.ErrConflict
		}
		return goal.RunID, nil
	}
	if !errors.Is(err, domain.ErrConflict) {
		return "", err
	}
	control, err := tx.ReadChannelControl(ctx, envelope.MessageKey())
	if err != nil {
		return "", err
	}
	if control.Binding.Owner != actor {
		return "", domain.ErrUnauthorized
	}
	if control.Request.Envelope.Hash() != envelope.Hash() {
		return "", domain.ErrConflict
	}
	return control.RunID, nil
}

func (s *Service) AdvanceChannelCursor(ctx context.Context, actor string, expected domain.ChannelCursor, offset int64, updates []domain.ChannelUpdate) (domain.ChannelCursor, error) {
	if !expected.Valid() || expected.Owner != actor || offset < 0 || len(updates) > 20 {
		return domain.ChannelCursor{}, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelCursor{}, err
	}
	var result domain.ChannelCursor
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := channelCursor(ctx, tx, actor, expected.AccountID)
		if err != nil {
			return err
		}
		if current != expected || offset != current.PollOffset(s.now().UnixMilli()) {
			return domain.ErrConflict
		}
		previous := int64(-1)
		for _, update := range updates {
			if !update.Valid() || update.AccountID != current.AccountID || update.Sequence < offset || update.Sequence <= previous {
				return domain.ErrInvalidRequest
			}
			receipt, err := tx.ReadChannelReception(ctx, update.AccountID, update.Sequence)
			if err != nil {
				return err
			}
			if receipt.Owner != actor || receipt.UpdateHash != update.Hash() {
				return domain.ErrConflict
			}
			previous = update.Sequence
		}
		result = current
		if len(updates) == 0 {
			return nil
		}
		result.Version++
		result.NextOffset = previous + 1
		result.LastUpdateAt = s.now().UnixMilli()
		return tx.CASChannelCursor(ctx, result, current.Version)
	})
	if err != nil {
		return domain.ChannelCursor{}, err
	}
	return result, nil
}
