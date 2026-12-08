package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
)

func (s *Service) CreateEvolutionCase(ctx context.Context, actor, project string, c domain.CaseCommand) (domain.EvolutionCase, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.EvolutionCase{}, err
	}
	return evolution.New(s.store, s.evidence).CreateCase(ctx, actor, project, c)
}
func (s *Service) ReadEvolutionCase(ctx context.Context, actor, id string) (domain.EvolutionCase, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.EvolutionCase{}, err
	}
	return evolution.New(s.store, s.evidence).ReadCase(ctx, actor, id)
}
func (s *Service) ReadRelatedCases(ctx context.Context, actor, id, after string) (domain.CasePage, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.CasePage{}, err
	}
	return evolution.New(s.store, s.evidence).RelatedCases(ctx, actor, id, after)
}
func (s *Service) PrepareCaseReplay(ctx context.Context, actor, id string) (domain.ReplayReadiness, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ReplayReadiness{}, err
	}
	return evolution.New(s.store, s.evidence).PrepareReplay(ctx, actor, id)
}
