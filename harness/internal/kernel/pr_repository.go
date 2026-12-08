package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithPRReader(reader ports.PRReader) Option { return func(s *Service) { s.prReader = reader } }

// RegisterPRRepository declares an immutable provider identity for an existing
// project remote. Actual reads must verify that ID; registration is not approval.
func (s *Service) RegisterPRRepository(ctx context.Context, actor string, request domain.PRRepositoryRegistration) (domain.PRRepositoryRecord, error) {
	var result domain.PRRepositoryRecord
	if !s.operators[actor] {
		return result, domain.ErrUnauthorized
	}
	if !request.Valid() {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		project, err := tx.ReadProject(ctx, request.ProjectID)
		if err != nil {
			return err
		}
		remote, err := tx.ReadSyncRemote(ctx, request.ProjectID, request.RemoteID)
		if err != nil {
			return err
		}
		if project.Owner != actor || remote.Owner != actor {
			return domain.ErrUnauthorized
		}
		if !request.Repository.MatchesEndpoint(remote.Registration.Endpoint) {
			return domain.ErrConflict
		}
		result = domain.PRRepositoryRecord{Registration: request, Remote: remote, Owner: actor, CreatedAt: s.now().UnixMilli()}
		prior, err := tx.ReadPRRepository(ctx, request.ProjectID, request.RemoteID)
		if err == nil {
			result.CreatedAt = prior.CreatedAt
			if result != prior {
				return domain.ErrConflict
			}
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return tx.InsertPRRepository(ctx, result)
	})
	return result, err
}
