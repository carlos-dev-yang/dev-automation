package kernel

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// AwaitDevelopmentApproval is an internal coordinator action. The accepted
// immutable plan/batch is the pending approval target; no worker Decision is made.
func (s *Service) AwaitDevelopmentApproval(ctx context.Context, id domain.RunID) (domain.Run, error) {
	var result domain.Run
	if s.development == nil {
		return result, domain.ErrUnsupported
	}
	var snapshot developmentState
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		snapshot, err = readDevelopmentState(ctx, tx, id)
		return err
	})
	if err != nil {
		return result, err
	}
	mode, err := s.development.DevelopmentApprovalMode(ctx, snapshot.Run, snapshot.Parent)
	if err != nil {
		return result, err
	}
	if mode != "owner" {
		return result, domain.ErrUnsupported
	}
	if err := s.verifyDevelopmentEvidence(ctx, snapshot); err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := readDevelopmentState(ctx, tx, id)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, snapshot) {
			return domain.ErrConflict
		}
		if current.Run.Status == domain.RunWaiting {
			result = current.Run
			return nil
		}
		if err := domain.CheckRunTransition(current.Run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: "approval"}); err != nil {
			return err
		}
		next := current.Run
		next.Status, next.WaitReason = domain.RunWaiting, "approval"
		if err := tx.CASRun(ctx, next, current.Run.Version); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(current.Source)
		if err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "development.approval_waiting", EntityID: current.Gate.ID, Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		next.Version++
		result = next
		return nil
	})
	if err != nil {
		return domain.Run{}, err
	}
	return result, nil
}
