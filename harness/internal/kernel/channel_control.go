package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) ApplyChannelControl(ctx context.Context, operator string, request domain.ChannelControlRequest) (domain.ChannelControlReceipt, error) {
	var receipt domain.ChannelControlReceipt
	if !request.Valid() {
		return receipt, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(operator); err != nil {
		return receipt, err
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		binding, err := tx.ReadChannelBinding(ctx, request.Envelope.Identity)
		if err != nil {
			return err
		}
		if binding.Owner != operator || !binding.Command.Enabled {
			return domain.ErrUnauthorized
		}
		prior, err := tx.ReadChannelControl(ctx, request.Envelope.MessageKey())
		if err == nil {
			if prior.Binding.Owner != operator || prior.RequestHash != request.Hash() {
				return domain.ErrConflict
			}
			receipt = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err := requireUnrejectedChannelMessage(ctx, tx, request.Envelope.MessageKey()); err != nil {
			return err
		}
		if binding.Revision != request.ExpectedBindingRevision {
			return domain.ErrConflict
		}
		run, err := tx.ReadRun(ctx, request.RunID)
		if err != nil {
			return err
		}
		if run.Request.Actor != operator || run.Request.ProjectID != binding.Command.ProjectID {
			return domain.ErrUnauthorized
		}
		if run.Version != request.ExpectedRunVersion {
			return domain.ErrConflict
		}
		if err := s.applyChannelAction(ctx, tx, operator, request); err != nil {
			return err
		}
		run, err = tx.ReadRun(ctx, request.RunID)
		if err != nil {
			return err
		}
		receipt = domain.ChannelControlReceipt{Request: request, Binding: binding, RequestHash: request.Hash(), RunID: run.ID, ResultStatus: run.Status, ResultVersion: run.Version, AcceptedAt: s.now().UnixMilli()}
		if err := tx.InsertChannelControl(ctx, receipt); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "channel.control_received", EntityID: request.Envelope.MessageKey(), Payload: request.Action, CreatedAt: receipt.AcceptedAt})
	})
	if err != nil {
		return domain.ChannelControlReceipt{}, err
	}
	return receipt, nil
}
func (s *Service) applyChannelAction(ctx context.Context, tx ports.StateTx, actor string, request domain.ChannelControlRequest) error {
	if request.Action == "cancel" {
		return s.cancelRun(ctx, tx, request.RunID, actor)
	}
	decision, err := tx.ReadDecision(ctx, request.DecisionID)
	if err != nil {
		return err
	}
	if decision.RunID != request.RunID {
		return domain.ErrConflict
	}
	return s.answerDecision(ctx, tx, request.DecisionID, actor, request.ExpectedRunVersion, request.Answer, request.ScopeConfirmed)
}
