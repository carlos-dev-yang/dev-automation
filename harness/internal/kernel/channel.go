package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) ReadChannelBinding(ctx context.Context, actor string, identity domain.ChannelIdentity) (domain.ChannelBindingRecord, error) {
	var r domain.ChannelBindingRecord
	if !identity.Valid() {
		return r, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return r, err
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		r, err = tx.ReadChannelBinding(ctx, identity)
		if err == nil && r.Owner != actor {
			return domain.ErrUnauthorized
		}
		return err
	})
	if err != nil {
		return domain.ChannelBindingRecord{}, err
	}
	return r, nil
}
func (s *Service) SetChannelBinding(ctx context.Context, actor string, c domain.ChannelBindingCommand) (domain.ChannelBindingRecord, error) {
	var r domain.ChannelBindingRecord
	if !c.Valid() {
		return r, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return r, err
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		p, err := tx.ReadProject(ctx, c.ProjectID)
		if err != nil {
			return err
		}
		if p.Owner != actor {
			return domain.ErrUnauthorized
		}
		current, err := tx.ReadChannelBinding(ctx, c.Identity)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil && current.Owner != actor {
			return domain.ErrUnauthorized
		}
		prior, err := tx.FindChannelBindingCommand(ctx, c.Identity, c.CommandID)
		if err == nil {
			if prior.Owner != actor || prior.Command != c {
				return domain.ErrConflict
			}
			r = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if current.Revision != c.ExpectedRevision {
			return domain.ErrConflict
		}
		r = domain.ChannelBindingRecord{Command: c, Owner: actor, Revision: c.ExpectedRevision + 1, CreatedAt: s.now().UnixMilli()}
		return tx.InsertChannelBinding(ctx, r)
	})
	if err != nil {
		return domain.ChannelBindingRecord{}, err
	}
	return r, nil
}

// SubmitChannelGoal is a trusted gateway/operator entry, not an unauthenticated
// webhook. The gateway must establish external identity before calling it.
// Identity and routing proposals supplied by a worker are never authority.
func (s *Service) SubmitChannelGoal(ctx context.Context, operator string, request domain.ChannelGoalRequest) (domain.ChannelIntakeReceipt, error) {
	return s.submitChannelGoal(ctx, operator, request, "")
}
func (s *Service) submitChannelGoal(ctx context.Context, operator string, request domain.ChannelGoalRequest, chatID string) (domain.ChannelIntakeReceipt, error) {
	var receipt domain.ChannelIntakeReceipt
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
		prior, err := tx.ReadChannelIntake(ctx, request.Envelope.MessageKey())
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
		project, err := tx.ReadProject(ctx, binding.Command.ProjectID)
		if err != nil {
			return err
		}
		e := request.Envelope
		intake := domain.IntakeRequest{Actor: binding.Owner, ProjectID: project.ID, RepoID: project.RepoID, Source: e.Source(), ExternalKey: e.MessageID, Text: e.Text, Payload: e.Payload, Attachments: e.Attachments, Goal: request.Goal, Routing: request.Routing}
		if err := intake.Validate(); err != nil {
			return err
		}
		var run domain.Run
		if chatID == "" {
			run, err = s.submitRun(ctx, tx, intake)
		} else {
			turn, e := tx.ReadChat(ctx, chatID)
			if e != nil {
				return e
			}
			if turn.Project != project.ID || turn.Actor != operator || turn.Proposal == nil || turn.Proposal.Goal != request.Goal || request.Goal == domain.GoalValidated && request.Envelope.Text != "/approve" {
				return domain.ErrConflict
			}
			err = s.admitChat(ctx, tx, turn, &run, &intake)
		}
		if err != nil {
			return err
		}
		receipt = domain.ChannelIntakeReceipt{Request: request, Binding: binding, RequestHash: request.Hash(), RunID: run.ID, IntakeHash: run.InputHash, AcceptedAt: s.now().UnixMilli()}
		if err := tx.InsertChannelIntake(ctx, receipt); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "channel.received", EntityID: e.MessageKey(), Payload: "{}", CreatedAt: receipt.AcceptedAt})
	})
	if err != nil {
		return domain.ChannelIntakeReceipt{}, err
	}
	return receipt, nil
}

func requireUnrejectedChannelMessage(ctx context.Context, tx ports.StateTx, key string) error {
	rejected, err := tx.ChannelMessageRejected(ctx, key)
	if err != nil {
		return err
	}
	if rejected {
		return domain.ErrConflict
	}
	return nil
}
