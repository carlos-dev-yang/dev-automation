package kernel

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) blockDevelopmentActivation(ctx context.Context, expected domain.Run, code string) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readDevelopmentState(ctx, tx, expected.ID)
		if err != nil {
			return err
		}
		if x.Run.Version != expected.Version || x.Run.Status != domain.RunActive {
			return domain.ErrConflict
		}
		if err := domain.CheckRunTransition(x.Run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: "approval"}); err != nil {
			return err
		}
		next := x.Run
		next.Status, next.WaitReason = domain.RunWaiting, "approval"
		if err := tx.CASRun(ctx, next, x.Run.Version); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(domain.PreparationBlock{BatchID: x.Gate.ID, Code: code})
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: next.ID, Kind: "development.activation_blocked", EntityID: x.Gate.ID, Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
	})
}

func (s *Service) pendingActivationBlock(ctx context.Context, run domain.Run) (*domain.PreparationBlock, error) {
	if run.Status != domain.RunWaiting || run.WaitReason != "approval" {
		return nil, nil
	}
	var result *domain.PreparationBlock
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readDevelopmentState(ctx, tx, run.ID)
		if err != nil {
			return err
		}
		if x.Run.Version != run.Version {
			return domain.ErrConflict
		}
		block, err := tx.ReadPreparationBlock(ctx, run.ID, "activation", x.Gate.ID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		result = &block
		return nil
	})
	return result, err
}
