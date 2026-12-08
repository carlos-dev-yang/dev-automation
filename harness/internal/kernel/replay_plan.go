package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
)

func (s *Service) CreateReplayPlan(ctx context.Context, actor, project string, c domain.ReplayPlanCommand) (domain.ReplayPlan, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ReplayPlan{}, err
	}
	return evolution.New(s.store, s.evidence).CreateReplayPlan(ctx, actor, project, c)
}
func (s *Service) ReadReplayPlan(ctx context.Context, actor, id string) (domain.ReplayPlan, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ReplayPlan{}, err
	}
	return evolution.New(s.store, s.evidence).ReadReplayPlan(ctx, actor, id)
}
