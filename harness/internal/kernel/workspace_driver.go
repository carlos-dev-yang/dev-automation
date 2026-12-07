package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"time"
)

type WorkspaceDriver struct {
	service  *Service
	provider ports.WorkspaceProvider
}

func NewWorkspaceDriver(service *Service, provider ports.WorkspaceProvider) *WorkspaceDriver {
	return &WorkspaceDriver{service: service, provider: provider}
}
func (d *WorkspaceDriver) PrepareEffect(ctx context.Context, id domain.EffectID) error {
	r, err := d.service.BeginWorkspacePreparation(ctx, id)
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, time.Minute)
	observed, createErr := d.provider.Create(work, r)
	cancel()
	return d.record(ctx, id, observed, createErr)
}
func (d *WorkspaceDriver) RecoverEffect(ctx context.Context, id domain.EffectID) error {
	var r domain.Resource
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error { var err error; r, err = tx.ResourceForEffect(ctx, id); return err })
	if err != nil {
		return err
	}
	if r.State == "present" {
		return nil
	}
	if r.State != "creating" && r.State != "unknown" {
		return domain.ErrConflict
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	observed, observeErr := d.provider.ObserveCreated(work, r)
	cancel()
	return d.record(ctx, id, observed, observeErr)
}
func (d *WorkspaceDriver) record(ctx context.Context, id domain.EffectID, observed domain.WorktreeSpec, callErr error) error {
	record, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	if callErr != nil {
		return errors.Join(callErr, d.service.RecordWorkspaceUnknown(record, id))
	}
	if err := d.service.RecordWorkspacePrepared(record, id, observed); err != nil {
		return errors.Join(err, d.service.RecordWorkspaceUnknown(record, id))
	}
	return nil
}
