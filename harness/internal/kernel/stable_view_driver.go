package kernel

import (
	"context"
	"errors"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type StableViewDriver struct {
	service  *Service
	provider ports.StableViewProvider
}

func NewStableViewDriver(s *Service, p ports.StableViewProvider) *StableViewDriver {
	return &StableViewDriver{service: s, provider: p}
}
func (d *StableViewDriver) PrepareEffect(ctx context.Context, id domain.EffectID) error {
	if d.provider == nil {
		return domain.ErrUnsupported
	}
	request, err := d.service.BeginStableViewPreparation(ctx, id)
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, time.Minute)
	observed, callErr := d.provider.PrepareView(work, request)
	cancel()
	return d.record(ctx, id, observed, callErr)
}
func (d *StableViewDriver) RecoverEffect(ctx context.Context, id domain.EffectID) error {
	if d.provider == nil {
		return domain.ErrUnsupported
	}
	var request domain.StableViewRequest
	complete := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		r, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		if e.Kind != "prepare_stable_view" || r.Kind != "stable_view" {
			return domain.ErrConflict
		}
		if e.State == "succeeded" && r.State == "present" {
			complete = true
			return nil
		}
		if (e.State != "executing" && e.State != "unknown") || (r.State != "creating" && r.State != "unknown") {
			return domain.ErrConflict
		}
		return domain.DecodeStrict([]byte(e.Payload), &request)
	})
	if err != nil || complete {
		return err
	}
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	observed, callErr := d.provider.ObserveViewPrepared(work, request)
	cancel()
	return d.record(ctx, id, observed, callErr)
}
func (d *StableViewDriver) record(ctx context.Context, id domain.EffectID, observed domain.StableViewSpec, callErr error) error {
	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if callErr != nil {
		return errors.Join(callErr, d.service.RecordStableViewUnknown(record, id))
	}
	if err := d.service.RecordStableViewPrepared(record, id, observed); err != nil {
		return errors.Join(err, d.service.RecordStableViewUnknown(record, id))
	}
	return nil
}
