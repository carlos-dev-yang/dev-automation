package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithChatCapability(c domain.ExecutorCapability) Option {
	return func(s *Service) { s.chatCapability = c }
}
func WithOperators(actors []string) Option {
	return func(s *Service) {
		s.operators = map[string]bool{}
		for _, actor := range actors {
			if actor != "" {
				s.operators[actor] = true
			}
		}
	}
}
func WithTrustValidator(validator ports.TrustSnapshotValidator) Option {
	return func(s *Service) { s.trustValidator = validator }
}
func (s *Service) ActivateTrustSource(ctx context.Context, actor string, request domain.ActivationRequest) (domain.Activation, error) {
	if !s.operators[actor] {
		return domain.Activation{}, domain.ErrUnauthorized
	}
	if !request.Valid() {
		return domain.Activation{}, domain.ErrInvalidRequest
	}
	if s.trustValidator == nil || s.evidence == nil {
		return domain.Activation{}, domain.ErrUnsupported
	}
	if err := s.trustValidator.Validate(ctx, request.Kind, request.Scope, request.Snapshot); err != nil {
		return domain.Activation{}, err
	}
	if err := s.verifyDecisionOrigin(ctx, request.Kind, request.Snapshot); err != nil {
		return domain.Activation{}, err
	}
	activated := domain.Activation{Kind: request.Kind, Scope: request.Scope, Generation: request.ExpectedGeneration + 1, Snapshot: request.Snapshot, Actor: actor, ApprovalRef: request.ApprovalRef, Reason: request.Reason, CreatedAt: s.now().UTC().UnixMilli()}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, err := tx.ReadActivation(ctx, request.Kind, request.Scope)
		if errors.Is(err, domain.ErrNotFound) {
			if request.ExpectedGeneration != 0 {
				return domain.ErrConflict
			}
		} else if err != nil {
			return err
		} else if prior.Generation != request.ExpectedGeneration {
			return domain.ErrConflict
		}
		if err := tx.PutArtifact(ctx, request.Snapshot); err != nil {
			return err
		}
		return s.saveCompatible(ctx, tx, activated, request.ExpectedGeneration)
	})
	return activated, err
}

func (s *Service) AuthorizeOperator(actor string) error {
	if actor == "" || !s.operators[actor] {
		return domain.ErrUnauthorized
	}
	return nil
}
