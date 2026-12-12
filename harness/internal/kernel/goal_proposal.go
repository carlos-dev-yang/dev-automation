package kernel

import (
	"context"
	"errors"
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
	return s.proposalProfile(ctx, project, p, sources)
}

// Resolve the final routing against one approved snapshot. Discard any
// preview produced before the advice, including on conflict or no match.
func (s *Service) proposalProfile(ctx context.Context, project string, p domain.GoalProposal, sources []domain.TrustSourceRef) (domain.GoalProposal, error) {
	p.SettingsSnapshot, p.ProposedCalls, p.ProposedTime = nil, nil, nil
	p.Stages = []domain.RolePolicy{}
	if p.Goal == domain.GoalValidated {
		p.Workflow = ""
	}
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
				preview := domain.Run{Request: domain.IntakeRequest{ProjectID: project, Text: p.Text, Routing: &p.Routing}, CreatedAt: s.now().UnixMilli()}
				paths := p.Routing.Assessment.Paths
				applied, err := settings.ApplyDecisions(preview, w, paths)
				if err == nil && p.Exploration != nil && p.Exploration.Advice != nil {
					_, err = applied.WithObligations(preview.Request, paths)
				}
				if errors.Is(err, domain.ErrUnsupported) {
					p.NeedsConfirmation = true
					p.Question = err.Error()
					return p, nil
				}
				if err != nil {
					return p, err
				}
				timed, err := w.ModelTimeBudget()
				if err != nil {
					return p, err
				}
				p.ProposedTime = &timed
				p.ProposedCalls = &domain.Budget{Limit: w.BudgetCalls, GateReserve: w.GateReserve}
				p.Stages = w.Roles
				p.SettingsSnapshot = &source.Snapshot
				p.Workflow = workflow
				return p, nil
			}
		}
	}
	if p.Exploration != nil && p.Exploration.Advice != nil && p.Exploration.Uncertainty == "low" {
		p.Question = "판단한 범위에 맞는 승인 설정이 없습니다. " + workflow + " / " + p.Routing.Grade
	}
	return p, nil // No registered profile is explicitly an empty suggestion, not capability.
}
