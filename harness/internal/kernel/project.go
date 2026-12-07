package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithProjectInspector(inspector ports.ProjectInspector) Option {
	return func(s *Service) { s.projectInspector = inspector }
}
func (s *Service) RegisterProject(ctx context.Context, actor string, request domain.ProjectRegistration) (domain.Project, error) {
	if !s.operators[actor] {
		return domain.Project{}, domain.ErrUnauthorized
	}
	if !request.Valid() {
		return domain.Project{}, domain.ErrInvalidRequest
	}
	if s.projectInspector == nil {
		return domain.Project{}, domain.ErrUnsupported
	}
	observed, err := s.projectInspector.InspectProject(ctx, request)
	if err != nil {
		return domain.Project{}, err
	}
	if observed.ID != request.ID || observed.RepoID != request.RepoID || observed.StableRef != request.StableRef {
		return domain.Project{}, domain.ErrConflict
	}
	observed.Owner = actor
	observed.CreatedAt = s.now().UTC().UnixMilli()
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, err := tx.ReadProject(ctx, request.ID)
		if err == nil {
			if prior.Owner != actor {
				return domain.ErrUnauthorized
			}
			observed.CreatedAt = prior.CreatedAt
			if prior != observed {
				return domain.ErrConflict
			}
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return tx.InsertProject(ctx, observed)
	})
	return observed, err
}
