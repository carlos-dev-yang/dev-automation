package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"strings"
)

func (s *Service) ProposeGoal(ctx context.Context, actor, project, text string) (domain.GoalProposal, error) {
	p, err := domain.ProposeNaturalGoal(text)
	if err != nil {
		return p, err
	}
	var registered domain.Project
	var sources []domain.TrustSourceRef
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		registered, err = tx.ReadProject(ctx, project)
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
	if explorer, ok := s.projectInspector.(interface {
		ExploreGoal(context.Context, domain.Project, string) (domain.ScopeReview, error)
	}); ok && p.Goal == domain.GoalValidated && len(p.Routing.Assessment.RiskFlags) == 0 {
		scope, err := explorer.ExploreGoal(ctx, registered, text)
		if err != nil {
			return p, err
		}
		p.Exploration = &scope
		p.Routing.Scope = p.Exploration
		if scope.Outcomes == 1 && len(scope.Paths) > 0 {
			p.Routing.Assessment.Paths = scope.Paths
			p.Routing.Assessment.SingleSlice = true
			p.Question = "고정 소스에서 찾은 변경 범위를 확인해 주세요. " + strings.Join(scope.Paths, ", ")
		} else {
			p.Question = "변경할 기존 문구나 동작을 구체적으로 알려 주세요."
		}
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
				preview := domain.Run{Request: domain.IntakeRequest{ProjectID: project}, CreatedAt: s.now().UnixMilli()}
				if _, err := settings.ApplyDecisions(preview, w, p.Routing.Assessment.Paths); err != nil {
					p.NeedsConfirmation = true
					p.Question = err.Error()
					break
				}
				p.Stages = w.Roles
				p.SettingsSnapshot = &source.Snapshot
				p.Workflow = workflow
				return p, nil
			}
		}
	}
	return p, nil // No registered profile is explicitly an empty suggestion, not capability.
}
