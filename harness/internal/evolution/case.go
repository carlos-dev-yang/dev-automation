package evolution

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func caseBasis(ctx context.Context, tx ports.StateTx, actor, project, hash string, c domain.CaseCommand) (domain.EvolutionFinding, *domain.EvolutionCase, error) {
	var f domain.EvolutionFinding
	if err := authorize(ctx, tx, actor, project); err != nil {
		return f, nil, err
	}
	prior, err := tx.FindEvolutionCase(ctx, project, c.CommandID)
	if err == nil {
		if prior.Actor != actor || prior.CommandHash != hash {
			return f, nil, domain.ErrConflict
		}
		return f, &prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return f, nil, err
	}
	f, err = readOwnedFinding(ctx, tx, actor, c.Finding.ID)
	if err != nil {
		return f, nil, err
	}
	if f.ProjectID != project {
		return f, nil, domain.ErrUnauthorized
	}
	if f.Version != c.Finding.Version {
		return f, nil, domain.ErrConflict
	}
	return f, nil, nil
}

func (s *Service) CreateCase(ctx context.Context, actor, project string, c domain.CaseCommand) (domain.EvolutionCase, error) {
	var result domain.EvolutionCase
	if err := c.Validate(); err != nil {
		return result, err
	}
	hash, err := c.Hash()
	if err != nil {
		return result, err
	}
	var f domain.EvolutionFinding
	var prior *domain.EvolutionCase
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		f, prior, err = caseBasis(ctx, tx, actor, project, hash, c)
		return err
	})
	if err != nil {
		return result, err
	}
	if prior != nil {
		return *prior, nil
	}
	if s.evidence == nil {
		return result, domain.ErrEvidenceUnavailable
	}
	source, err := s.caseSource(ctx, f, c.AttemptID)
	if err != nil {
		return result, err
	}
	input, err := s.persistCaseText(ctx, c.Input)
	if err != nil {
		return result, err
	}
	fixtures := []domain.CaseFixture{}
	for _, fixture := range c.Fixtures {
		ref, err := s.persistCaseText(ctx, fixture.Content)
		if err != nil {
			return result, err
		}
		fixtures = append(fixtures, domain.CaseFixture{Name: fixture.Name, Body: ref})
	}
	result = domain.EvolutionCase{Assertions: c.Assertions, ID: rand.Text(), ProjectID: project, Actor: actor, CommandID: c.CommandID, CommandHash: hash, Finding: c.Finding, Name: c.Name, Input: input, RedactionNote: c.RedactionNote, Expected: c.Expected, Environment: c.Environment, ExternalMode: c.ExternalMode, Fixtures: fixtures, Source: source, CreatedAt: time.Now().UTC().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		f, prior, err := caseBasis(ctx, tx, actor, project, hash, c)
		if err != nil {
			return err
		}
		if prior != nil {
			result = *prior
			return nil
		}
		if err := tx.PutArtifact(ctx, result.Input); err != nil {
			return err
		}
		for _, fixture := range result.Fixtures {
			if err := tx.PutArtifact(ctx, fixture.Body); err != nil {
				return err
			}
		}
		if err := tx.InsertEvolutionCase(ctx, result); err != nil {
			return err
		}
		return findingEvent(ctx, tx, f, "evolution.case_created", result.ID)
	})
	if err != nil {
		return domain.EvolutionCase{}, err
	}
	return result, nil
}
func (s *Service) persistCaseText(ctx context.Context, text string) (domain.ArtifactRef, error) {
	stage, err := s.evidence.Stage(ctx, strings.NewReader(text), 65536)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return s.evidence.Finalize(ctx, stage)
}
func (s *Service) ReadCase(ctx context.Context, actor, id string) (domain.EvolutionCase, error) {
	var result domain.EvolutionCase
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		c, err := tx.ReadEvolutionCase(ctx, id)
		if err != nil {
			return err
		}
		if err := authorize(ctx, tx, actor, c.ProjectID); err != nil {
			return err
		}
		result = c
		return nil
	})
	if err != nil {
		return domain.EvolutionCase{}, err
	}
	return result, nil
}
func (s *Service) RelatedCases(ctx context.Context, actor, proposalID, after string) (domain.CasePage, error) {
	var result domain.CasePage
	if len(after) > 256 {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		p, err := tx.ReadImprovementProposal(ctx, proposalID)
		if err != nil {
			return err
		}
		if err := authorize(ctx, tx, actor, p.ProjectID); err != nil {
			return err
		}
		result, err = tx.RelatedCasePage(ctx, p.ProjectID, proposalID, after)
		return err
	})
	if err != nil {
		return domain.CasePage{}, err
	}
	return result, nil
}

// PrepareReplay reports that no replay executor is assembled. User-declared
// fixtures cannot authorize real external effects or consume the parent budget.
func (s *Service) PrepareReplay(ctx context.Context, actor, id string) (domain.ReplayReadiness, error) {
	c, err := s.ReadCase(ctx, actor, id)
	if err != nil {
		return domain.ReplayReadiness{}, err
	}
	reasons := append([]string{"replay_executor_unavailable"}, c.Source.Missing...)
	return domain.ReplayReadiness{CaseID: id, Reasons: reasons}, domain.ErrUnsupported
}
