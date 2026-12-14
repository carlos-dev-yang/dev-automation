package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"strings"
)

func (s *Service) ActivatePublication(ctx context.Context, actor string, c domain.PublicationActivationCommand) (domain.PublicationActivation, error) {
	var result domain.PublicationActivation
	if err := s.AuthorizeOperator(actor); err != nil {
		return result, err
	}
	if c.CommandID == "" || c.PublicationID == "" || c.ExpectedGeneration < 0 || strings.TrimSpace(c.Reason) == "" {
		return result, domain.ErrInvalidRequest
	}
	p, err := s.ReadPublication(ctx, actor, c.PublicationID)
	if err != nil {
		return result, err
	}
	existing := false
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		raw, err := tx.ReadPublicationApplication(ctx, p.ID, "activate", c.CommandID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		existing = true
		return decodeActivationReplay(raw, c, actor, &result)
	})
	if err != nil || existing {
		return result, err
	}
	if s.trustValidator == nil {
		return result, domain.ErrUnsupported
	}
	if err := s.trustValidator.Validate(ctx, p.Command.Kind, p.Command.Scope, p.Command.Snapshot); err != nil {
		return result, err
	}
	if err := s.verifyDecisionOrigin(ctx, p.Command.Kind, p.Command.Snapshot); err != nil {
		return result, err
	}
	a := domain.Activation{Kind: p.Command.Kind, Scope: p.Command.Scope, Snapshot: p.Command.Snapshot, Generation: c.ExpectedGeneration + 1, Actor: actor, ApprovalRef: p.Command.ApprovalRef, Reason: c.Reason, CreatedAt: s.now().UnixMilli()}
	result = domain.PublicationActivation{Command: c, Activation: a}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		raw, err := tx.ReadPublicationApplication(ctx, p.ID, "activate", c.CommandID)
		if err == nil {
			return decodeActivationReplay(raw, c, actor, &result)
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err := s.saveCompatible(ctx, tx, a, c.ExpectedGeneration); err != nil {
			return err
		}
		encoded, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		return tx.InsertPublicationApplication(ctx, p.ID, "activate", c.CommandID, string(encoded))
	})
	return result, err
}
func decodeActivationReplay(raw string, c domain.PublicationActivationCommand, actor string, result *domain.PublicationActivation) error {
	if err := domain.DecodeStrict([]byte(raw), result); err != nil {
		return err
	}
	if result.Activation.Actor != actor || !reflect.DeepEqual(result.Command, c) {
		return domain.ErrConflict
	}
	return nil
}
