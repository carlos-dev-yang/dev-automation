package kernel

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) PrepareChannelDelivery(ctx context.Context, actor string, id domain.RunID, sequence int64) (domain.ChannelDelivery, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelDelivery{}, err
	}
	if id == "" || sequence <= 0 {
		return domain.ChannelDelivery{}, domain.ErrInvalidRequest
	}
	var result domain.ChannelDelivery
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = s.prepareChannelDelivery(ctx, tx, actor, id, sequence)
		return err
	})
	if err != nil {
		return domain.ChannelDelivery{}, err
	}
	return result, nil
}

func (s *Service) prepareChannelDelivery(ctx context.Context, tx ports.StateTx, actor string, id domain.RunID, sequence int64) (domain.ChannelDelivery, error) {
	var result domain.ChannelDelivery
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	if run.Request.Actor != actor {
		return result, domain.ErrUnauthorized
	}
	origin, err := tx.ReadChannelOrigin(ctx, id)
	if err != nil {
		return result, err
	}
	if origin.Binding.Owner != actor || origin.Binding.Command.ProjectID != run.Request.ProjectID {
		return result, domain.ErrUnauthorized
	}
	binding, err := deliveryBinding(ctx, tx, origin.Binding)
	if err != nil {
		return result, err
	}
	prior, err := tx.ReadChannelDelivery(ctx, domain.ChannelDeliveryID(id, sequence))
	if err == nil {
		if prior.Binding.Owner != actor || prior.OriginMessageKey != origin.Request.Envelope.MessageKey() {
			return result, domain.ErrConflict
		}
		result = prior
		return result, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	event, err := tx.ReadEventNotice(ctx, id, sequence)
	if err != nil {
		return result, err
	}
	if !domain.ChannelNoticeEvent(event.Kind) {
		return result, domain.ErrUnsupported
	}
	notice, err := makeChannelNotice(ctx, tx, run, event)
	if err != nil {
		return result, err
	}
	now := s.now().UTC().UnixMilli()
	result = domain.ChannelDelivery{ID: domain.ChannelDeliveryID(id, sequence), Version: 1, OriginMessageKey: origin.Request.Envelope.MessageKey(), Binding: binding, Notice: notice, Status: "pending", CreatedAt: now, UpdatedAt: now}
	return result, tx.InsertChannelDelivery(ctx, result)
}

func makeChannelNotice(ctx context.Context, tx ports.StateTx, run domain.Run, event domain.EventNotice) (domain.ChannelNotice, error) {
	notice := domain.ChannelNotice{Event: event, RunVersion: run.Version, RunStatus: run.Status, Goal: run.Request.Goal, WaitReason: run.WaitReason, CancelRequested: run.CancelRequested}
	finalization, err := tx.ReadFinalization(ctx, run.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.ChannelNotice{}, err
	}
	if err == nil {
		notice.FinalizationStatus = finalization.Status
	}
	return addChannelQuestion(ctx, tx, run, notice)
}

func addChannelQuestion(ctx context.Context, tx ports.StateTx, run domain.Run, notice domain.ChannelNotice) (domain.ChannelNotice, error) {
	if !run.CancelRequested && !run.Status.Terminal() {
		d, err := tx.CurrentChannelDecision(ctx, run.ID, run.PlanRevision)
		if err == nil {
			preview := domain.PreviewChannelQuestion(d.Details)
			notice.DecisionID, notice.DecisionStatus, notice.Question = d.ID, d.Status, &preview
			return notice, nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return domain.ChannelNotice{}, err
		}
	}
	event := notice.Event
	if event.Kind == "decision.opened" {
		d, err := tx.ReadDecision(ctx, event.EntityID)
		if err != nil {
			return domain.ChannelNotice{}, err
		}
		if d.RunID != run.ID {
			return domain.ChannelNotice{}, domain.ErrConflict
		}
		notice.DecisionID, notice.DecisionStatus = d.ID, d.Status
	}
	return notice, nil
}

func deliveryBinding(ctx context.Context, tx ports.StateTx, original domain.ChannelBindingRecord) (domain.ChannelBindingRecord, error) {
	current, err := tx.ReadChannelBinding(ctx, original.Command.Identity)
	if err != nil {
		return domain.ChannelBindingRecord{}, err
	}
	if !current.Command.Enabled || current.Owner != original.Owner || current.Command.ProjectID != original.Command.ProjectID {
		return domain.ChannelBindingRecord{}, domain.ErrUnauthorized
	}
	return current, nil
}

func (s *Service) withChannelDelivery(ctx context.Context, actor, id string, apply func(ports.StateTx, *domain.ChannelDelivery) error) (domain.ChannelDelivery, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ChannelDelivery{}, err
	}
	if id == "" {
		return domain.ChannelDelivery{}, domain.ErrInvalidRequest
	}
	var result domain.ChannelDelivery
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = tx.ReadChannelDelivery(ctx, id)
		if err != nil {
			return err
		}
		if result.Binding.Owner != actor {
			return domain.ErrUnauthorized
		}
		run, err := tx.ReadRun(ctx, result.Notice.Event.RunID)
		if err != nil {
			return err
		}
		if run.Request.Actor != actor || run.Request.ProjectID != result.Binding.Command.ProjectID {
			return domain.ErrUnauthorized
		}
		if apply != nil {
			return apply(tx, &result)
		}
		return nil
	})
	if err != nil {
		return domain.ChannelDelivery{}, err
	}
	return result, nil
}

func (s *Service) saveChannelDelivery(ctx context.Context, tx ports.StateTx, d *domain.ChannelDelivery) error {
	expected := d.Version
	d.Version++
	d.UpdatedAt = s.now().UTC().UnixMilli()
	return tx.CASChannelDelivery(ctx, *d, expected)
}

func (s *Service) ReadChannelDelivery(ctx context.Context, actor, id string) (domain.ChannelDelivery, error) {
	return s.withChannelDelivery(ctx, actor, id, nil)
}

// BeginChannelDelivery grants one external send right. A retried/lost response
// never reissues that right; the caller reads/reconciles the existing claim.
func (s *Service) BeginChannelDelivery(ctx context.Context, actor, id string, version int64) (domain.ChannelDelivery, error) {
	return s.withChannelDelivery(ctx, actor, id, func(tx ports.StateTx, d *domain.ChannelDelivery) error {
		if d.Version != version || d.Status != "pending" {
			return domain.ErrConflict
		}
		binding, err := deliveryBinding(ctx, tx, d.Binding)
		if err != nil {
			return err
		}
		claim, err := newID()
		if err != nil {
			return err
		}
		d.Status, d.ClaimID, d.DispatchBindingRevision = "sending", claim, binding.Revision
		return s.saveChannelDelivery(ctx, tx, d)
	})
}

func (s *Service) RecordChannelDelivery(ctx context.Context, actor, id string, observation domain.ChannelDeliveryObservation) (domain.ChannelDelivery, error) {
	if !observation.Valid() {
		return domain.ChannelDelivery{}, domain.ErrInvalidRequest
	}
	return s.withChannelDelivery(ctx, actor, id, func(tx ports.StateTx, d *domain.ChannelDelivery) error {
		if d.ClaimID != observation.ClaimID {
			return domain.ErrConflict
		}
		if d.Observation != nil && *d.Observation == observation {
			return nil
		}
		if d.Status != "sending" && d.Status != "unknown" {
			return domain.ErrConflict
		}
		// Once unknown, another unknown result cannot consume retries or replace
		// the first failure. A matching late definitive receipt can resolve it.
		if d.Status == "unknown" && observation.Outcome == "unknown" {
			return nil
		}
		d.Status = observation.Outcome
		if observation.Outcome == "not_sent" {
			d.Status = "failed"
		}
		d.Observation = &observation
		return s.saveChannelDelivery(ctx, tx, d)
	})
}

func (s *Service) RecoverChannelDelivery(ctx context.Context, actor, id string, version int64) (domain.ChannelDelivery, error) {
	return s.withChannelDelivery(ctx, actor, id, func(tx ports.StateTx, d *domain.ChannelDelivery) error {
		if d.Version != version || d.Status != "sending" {
			return domain.ErrConflict
		}
		d.Status = "unknown"
		d.Observation = &domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "unknown", FailureCode: "interrupted"}
		return s.saveChannelDelivery(ctx, tx, d)
	})
}

func (s *Service) CancelChannelDelivery(ctx context.Context, actor, id string, version int64) (domain.ChannelDelivery, error) {
	return s.withChannelDelivery(ctx, actor, id, func(tx ports.StateTx, d *domain.ChannelDelivery) error {
		if d.Version != version || d.Status != "pending" {
			return domain.ErrConflict
		}
		d.Status = "cancelled"
		return s.saveChannelDelivery(ctx, tx, d)
	})
}
