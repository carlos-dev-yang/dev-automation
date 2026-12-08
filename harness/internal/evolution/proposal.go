package evolution

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) Propose(ctx context.Context, actor, project string, c domain.ImprovementProposalCommand) (domain.ImprovementProposal, error) {
	if err := c.Validate(); err != nil {
		return domain.ImprovementProposal{}, err
	}
	var result domain.ImprovementProposal
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		if err := authorize(ctx, tx, actor, project); err != nil {
			return err
		}
		prior, err := tx.FindImprovementProposal(ctx, project, c.CommandID)
		if err == nil {
			if prior.Actor != actor || !reflect.DeepEqual(prior.Command, c) {
				return domain.ErrConflict
			}
			result = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		for _, ref := range c.Findings {
			f, err := readOwnedFinding(ctx, tx, actor, ref.ID)
			if err != nil {
				return err
			}
			if f.ProjectID != project {
				return domain.ErrUnauthorized
			}
			if f.Version != ref.Version {
				return domain.ErrConflict
			}
		}
		result = domain.ImprovementProposal{ID: rand.Text(), ProjectID: project, Actor: actor, Command: c, Status: "proposed", CreatedAt: time.Now().UTC().UnixMilli()}
		return tx.InsertImprovementProposal(ctx, result)
	})
	if err != nil {
		return domain.ImprovementProposal{}, err
	}
	return result, nil
}
func (s *Service) ReadProposal(ctx context.Context, actor, id string) (domain.ImprovementProposal, error) {
	var result domain.ImprovementProposal
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		p, err := tx.ReadImprovementProposal(ctx, id)
		if err != nil {
			return err
		}
		if err := authorize(ctx, tx, actor, p.ProjectID); err != nil {
			return err
		}
		result = p
		return nil
	})
	if err != nil {
		return domain.ImprovementProposal{}, err
	}
	return result, nil
}
