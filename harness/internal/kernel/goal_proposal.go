package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) ProposeGoal(ctx context.Context, actor, project, text string) (domain.GoalProposal, error) {
	p, err := domain.ProposeNaturalGoal(text)
	if err != nil {
		return p, err
	}
	var sources []domain.TrustSourceRef
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		registered, err := tx.ReadProject(ctx, project)
		if err != nil {
			return err
		}
		if registered.Owner != actor {
			return domain.ErrUnauthorized
		}
		sources, err = tx.ActiveSources(ctx, project)
		return err
	})
	if err != nil {
		return domain.GoalProposal{}, err
	}
	// Role/model/effort suggestions come from approved settings; no provider call
	// or guessed model names are used for classification.
	workflow := p.Workflow
	if workflow == "" {
		workflow = "dev-feature"
		if p.Routing.Assessment.SingleSlice {
			workflow = "quick-code"
		}
	}
	for _, source := range sources {
		if source.Kind != "settings" {
			continue
		}
		if s.evidence == nil {
			return p, domain.ErrEvidenceUnavailable
		}
		raw, err := s.evidence.Read(ctx, source.Snapshot)
		if err != nil {
			return p, err
		}
		var settings domain.SettingsSnapshot
		if err := domain.DecodeStrict(raw, &settings); err != nil {
			return p, err
		}
		if err := settings.Validate(); err != nil {
			return p, err
		}
		for _, w := range settings.Workflows {
			if w.Name == workflow && w.Grade == p.Routing.Grade {
				p.Stages = w.Roles
				p.SettingsSnapshot = &source.Snapshot
				p.Workflow = workflow
				return p, nil
			}
		}
	}
	return p, nil // No registered profile is explicitly an empty suggestion, not capability.
}
