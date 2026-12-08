// Package evolution records investigations and proposals. It has no executor,
// dispatcher, activation capability or authority to revise the source Run.
package evolution

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type Service struct {
	store    ports.StateStore
	evidence ports.EvidenceStore
}

func New(store ports.StateStore, evidence ports.EvidenceStore) *Service {
	return &Service{store, evidence}
}

func authorize(ctx context.Context, tx ports.StateTx, actor, project string) error {
	p, err := tx.ReadProject(ctx, project)
	if err != nil {
		return err
	}
	if actor == "" || p.Owner != actor {
		return domain.ErrUnauthorized
	}
	return nil
}

func (s *Service) PromoteFeedback(ctx context.Context, actor, id string) (domain.EvolutionFinding, error) {
	var result domain.EvolutionFinding
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		source, err := tx.ReadFeedback(ctx, id)
		if err != nil {
			return err
		}
		if err := authorize(ctx, tx, actor, source.ProjectID); err != nil {
			return err
		}
		prior, err := tx.FindEvolutionFinding(ctx, "feedback", source.ID)
		if err == nil {
			result = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		result = domain.EvolutionFinding{ID: rand.Text(), ProjectID: source.ProjectID, Owner: actor, SourceKind: "feedback", SourceID: source.ID, Source: source, Version: 1, Status: "candidate", Hypotheses: []domain.CauseHypothesis{}, AffectedScope: []string{}, CreatedAt: time.Now().UTC().UnixMilli()}
		if err := tx.InsertEvolutionFinding(ctx, result); err != nil {
			return err
		}
		if err := tx.MarkFeedbackTriaged(ctx, source.ID); err != nil {
			return err
		}
		return findingEvent(ctx, tx, result, "evolution.finding_created", result.ID)
	})
	if err != nil {
		return domain.EvolutionFinding{}, err
	}
	return result, nil
}

func readOwnedFinding(ctx context.Context, tx ports.StateTx, actor, id string) (domain.EvolutionFinding, error) {
	f, err := tx.ReadEvolutionFinding(ctx, id)
	if err != nil {
		return f, err
	}
	if err := authorize(ctx, tx, actor, f.ProjectID); err != nil {
		return domain.EvolutionFinding{}, err
	}
	return f, nil
}
func (s *Service) ReadFinding(ctx context.Context, actor, id string) (domain.EvolutionFinding, error) {
	var result domain.EvolutionFinding
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = readOwnedFinding(ctx, tx, actor, id)
		return err
	})
	if err != nil {
		return domain.EvolutionFinding{}, err
	}
	return result, nil
}
func findingEvent(ctx context.Context, tx ports.StateTx, f domain.EvolutionFinding, kind, entity string) error {
	if f.Source.RunID == "" {
		return nil
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: f.Source.RunID, Kind: kind, EntityID: entity, Payload: f.ID, CreatedAt: time.Now().UTC().UnixMilli()})
}
