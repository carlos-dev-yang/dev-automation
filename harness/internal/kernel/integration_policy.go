package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// SetIntegrationPolicy records desired policy with explicit optimistic revision.
// It performs no remote I/O, issues no effect, and grants no merge/check action.
func (s *Service) SetIntegrationPolicy(ctx context.Context, actor string, c domain.IntegrationPolicyCommand) (domain.IntegrationPolicyRecord, error) {
	var result domain.IntegrationPolicyRecord
	if !s.operators[actor] {
		return result, domain.ErrUnauthorized
	}
	if err := c.Validate(); err != nil {
		return result, err
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		project, err := tx.ReadProject(ctx, c.ProjectID)
		if err != nil {
			return err
		}
		if actor == "" || project.Owner != actor {
			return domain.ErrUnauthorized
		}
		repository, err := tx.ReadPRRepository(ctx, c.ProjectID, c.RemoteID)
		if err != nil {
			return err
		}
		if repository.Owner != actor || repository.Remote.Owner != actor {
			return domain.ErrUnauthorized
		}
		prior, err := tx.FindIntegrationPolicyCommand(ctx, c.ProjectID, c.RemoteID, c.CommandID)
		if err == nil {
			if prior.Owner != actor || !reflect.DeepEqual(prior.Command, c) {
				return domain.ErrConflict
			}
			result = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		current, err := tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: c.ProjectID, RemoteID: c.RemoteID})
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if current.Revision != c.ExpectedRevision {
			return domain.ErrConflict
		}
		result = domain.IntegrationPolicyRecord{Revision: current.Revision + 1, Owner: actor, CreatedAt: s.now().UTC().UnixMilli(), WorkBranchPattern: "refs/heads/codex/{run_id}", Project: project, Repository: repository, Command: c}
		result.Hash, err = result.Fingerprint()
		if err != nil {
			return err
		}
		return tx.InsertIntegrationPolicy(ctx, result)
	})
	if err != nil {
		return domain.IntegrationPolicyRecord{}, err
	}
	return result, nil
}
func (s *Service) ReadIntegrationPolicy(ctx context.Context, actor string, q domain.IntegrationPolicyQuery) (domain.IntegrationPolicyRecord, error) {
	var result domain.IntegrationPolicyRecord
	if !q.Valid() {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		project, err := tx.ReadProject(ctx, q.ProjectID)
		if err != nil {
			return err
		}
		if actor == "" || project.Owner != actor {
			return domain.ErrUnauthorized
		}
		result, err = tx.ReadIntegrationPolicy(ctx, q)
		return err
	})
	return result, err
}
