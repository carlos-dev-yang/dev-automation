package evolution

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) CreateReplayPlan(ctx context.Context, actor, project string, c domain.ReplayPlanCommand) (domain.ReplayPlan, error) {
	if err := c.Validate(); err != nil {
		return domain.ReplayPlan{}, err
	}
	var first domain.ReplayPlan
	var refs []domain.ArtifactRef
	var prior bool
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		first, refs, prior, err = prepareReplayPlan(ctx, tx, actor, project, c)
		return err
	})
	if err != nil {
		return domain.ReplayPlan{}, err
	}
	if prior {
		return first, nil
	}
	if s.evidence == nil {
		return domain.ReplayPlan{}, domain.ErrEvidenceUnavailable
	}
	for _, ref := range refs {
		if err := s.evidence.Verify(ctx, ref); err != nil {
			return domain.ReplayPlan{}, err
		}
	}
	var result domain.ReplayPlan
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		p, _, existing, err := prepareReplayPlan(ctx, tx, actor, project, c)
		if err != nil {
			return err
		}
		if !existing {
			if !reflect.DeepEqual(p.Spec, first.Spec) {
				return domain.ErrConflict
			}
			if err := tx.InsertReplayPlan(ctx, p); err != nil {
				return err
			}
		}
		result = p
		return nil
	})
	if err != nil {
		return domain.ReplayPlan{}, err
	}
	return result, nil
}

func prepareReplayPlan(ctx context.Context, tx ports.StateTx, actor, project string, c domain.ReplayPlanCommand) (domain.ReplayPlan, []domain.ArtifactRef, bool, error) {
	if err := authorize(ctx, tx, actor, project); err != nil {
		return domain.ReplayPlan{}, nil, false, err
	}
	prior, err := tx.FindReplayPlan(ctx, project, c.CommandID)
	if err == nil {
		if prior.Actor != actor || !reflect.DeepEqual(prior.Command, c) {
			return domain.ReplayPlan{}, nil, false, domain.ErrConflict
		}
		return prior, nil, true, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.ReplayPlan{}, nil, false, err
	}
	p, err := replayProposal(ctx, tx, project, c)
	if err != nil {
		return domain.ReplayPlan{}, nil, false, err
	}
	spec, refs, err := assembleReplaySpec(ctx, tx, project, p, c)
	if err != nil {
		return domain.ReplayPlan{}, nil, false, err
	}
	return domain.ReplayPlan{ID: rand.Text(), ProjectID: project, Actor: actor, Command: c, Spec: spec, Status: "planned", CreatedAt: time.Now().UTC().UnixMilli()}, refs, false, nil
}

func replayProposal(ctx context.Context, tx ports.StateTx, project string, c domain.ReplayPlanCommand) (domain.ImprovementProposal, error) {
	p, err := tx.ReadImprovementProposal(ctx, c.ProposalID)
	if err != nil {
		return p, err
	}
	if p.ProjectID != project {
		return p, domain.ErrUnauthorized
	}
	if c.MaxCalls > p.Command.MaxCalls {
		return p, domain.ErrInvalidRequest
	}
	for _, ref := range p.Command.Findings {
		f, err := tx.ReadEvolutionFinding(ctx, ref.ID)
		if err != nil {
			return p, err
		}
		if f.ProjectID != project || f.Version != ref.Version {
			return p, domain.ErrConflict
		}
	}
	return p, nil
}

func assembleReplaySpec(ctx context.Context, tx ports.StateTx, project string, proposal domain.ImprovementProposal, c domain.ReplayPlanCommand) (domain.ReplaySpec, []domain.ArtifactRef, error) {
	spec := domain.ReplaySpec{Baseline: c.Baseline, Candidate: c.Candidate, Cases: []domain.ReplayCaseSpec{}, MaxCalls: c.MaxCalls, MaxElapsedMillis: c.MaxElapsedMillis, MaxCostMicros: c.MaxCostMicros, Currency: c.Currency}
	var refs []domain.ArtifactRef
	related := false
	for _, selection := range c.Cases {
		item, err := tx.ReadEvolutionCase(ctx, selection.CaseID)
		if err != nil {
			return spec, nil, err
		}
		if item.ProjectID != project {
			return spec, nil, domain.ErrUnauthorized
		}
		related = related || slices.Contains(proposal.Command.Findings, item.Finding)
		spec.Cases = append(spec.Cases, domain.ReplayCaseSpec{CaseID: item.ID, CaseHash: item.CommandHash, Expected: item.Expected, Iterations: selection.Iterations, MinimumMatches: selection.MinimumMatches, MaxRegressions: selection.MaxRegressions})
		refs = append(refs, item.Input)
		for _, f := range item.Fixtures {
			refs = append(refs, f.Body)
		}
	}
	if !related {
		return spec, nil, domain.ErrInvalidRequest
	}
	return spec, refs, spec.Validate()
}

func (s *Service) ReadReplayPlan(ctx context.Context, actor, id string) (domain.ReplayPlan, error) {
	var result domain.ReplayPlan
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		p, err := tx.ReadReplayPlan(ctx, id)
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
		return domain.ReplayPlan{}, err
	}
	return result, nil
}
