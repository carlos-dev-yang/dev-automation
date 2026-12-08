package kernel

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithSyncRemoteInspector(inspector ports.SyncRemoteInspector) Option {
	return func(s *Service) { s.syncInspector = inspector }
}
func (s *Service) RegisterSyncRemote(ctx context.Context, actor string, request domain.SyncRemoteRegistration) (domain.SyncRemote, error) {
	var result domain.SyncRemote
	if !s.operators[actor] {
		return result, domain.ErrUnauthorized
	}
	if !request.Valid() {
		return result, domain.ErrInvalidRequest
	}
	project, err := s.store.ReadProject(ctx, request.ProjectID)
	if err != nil {
		return result, err
	}
	if project.Owner != actor {
		return result, domain.ErrUnauthorized
	}
	if s.syncInspector == nil {
		return result, domain.ErrUnsupported
	}
	if err := s.syncInspector.InspectSyncRemote(ctx, project, request); err != nil {
		return result, err
	}
	result = domain.SyncRemote{Registration: request, Owner: actor, PolicyVersion: "sync-v1", CreatedAt: s.now().UTC().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadProject(ctx, request.ProjectID)
		if err != nil {
			return err
		}
		if current != project {
			return domain.ErrConflict
		}
		prior, err := tx.ReadSyncRemote(ctx, request.ProjectID, request.ID)
		if err == nil {
			result.CreatedAt = prior.CreatedAt
			if prior != result {
				return domain.ErrConflict
			}
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return tx.InsertSyncRemote(ctx, result)
	})
	return result, err
}
