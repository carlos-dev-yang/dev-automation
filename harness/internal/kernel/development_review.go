package kernel

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// ReadDevelopmentReview performs no compilation, state transition, or AI work.
// Approval always rechecks the returned version and evidence independently.
func (s *Service) ReadDevelopmentReview(ctx context.Context, id domain.RunID, actor string) (domain.DevelopmentReview, error) {
	var result domain.DevelopmentReview
	if actor == "" {
		return result, domain.ErrUnauthorized
	}
	if s.development == nil || s.evidence == nil {
		return result, domain.ErrUnsupported
	}
	var snapshot developmentState
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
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
	if (mode != "owner" && mode != "within_scope") || (mode == "within_scope" && len(snapshot.Gate.Roles) == 0) {
		return result, domain.ErrUnauthorized
	}
	if err := s.verifyDevelopmentEvidence(ctx, snapshot); err != nil {
		return result, err
	}
	frame, err := s.evidence.Read(ctx, snapshot.Source.Frame.Body)
	if err != nil {
		return result, err
	}
	blueprint, err := s.evidence.Read(ctx, snapshot.Source.Blueprint.Body)
	if err != nil {
		return result, err
	}
	// Do not offer a plan cancelled or replaced during evidence I/O.
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := readDevelopmentState(ctx, tx, id)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, snapshot) {
			return domain.ErrConflict
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	return domain.DevelopmentReview{RunID: id, RunVersion: snapshot.Run.Version, PlanRevision: snapshot.Run.PlanRevision, ApprovalMode: mode, Source: snapshot.Source, FrameBody: string(frame), BlueprintBody: string(blueprint)}, nil
}
