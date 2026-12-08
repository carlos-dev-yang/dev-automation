package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
)

func (s *Service) TriageFeedback(ctx context.Context, actor, id string) (domain.EvolutionFinding, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.EvolutionFinding{}, err
	}
	return evolution.New(s.store, s.evidence).PromoteFeedback(ctx, actor, id)
}
func (s *Service) ReadEvolutionFinding(ctx context.Context, actor, id string) (domain.EvolutionFinding, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.EvolutionFinding{}, err
	}
	return evolution.New(s.store, s.evidence).ReadFinding(ctx, actor, id)
}
func (s *Service) ReviewEvolutionFinding(ctx context.Context, actor, id string, c domain.FindingReviewCommand) (domain.FindingReview, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.FindingReview{}, err
	}
	return evolution.New(s.store, s.evidence).ReviewFinding(ctx, actor, id, c)
}
func (s *Service) ProposeImprovement(ctx context.Context, actor, project string, c domain.ImprovementProposalCommand) (domain.ImprovementProposal, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ImprovementProposal{}, err
	}
	return evolution.New(s.store, s.evidence).Propose(ctx, actor, project, c)
}
func (s *Service) ReadImprovementProposal(ctx context.Context, actor, id string) (domain.ImprovementProposal, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ImprovementProposal{}, err
	}
	return evolution.New(s.store, s.evidence).ReadProposal(ctx, actor, id)
}

func (s *Service) ReadFindingHistory(ctx context.Context, actor, id string, after int64) (domain.FindingHistory, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.FindingHistory{}, err
	}
	return evolution.New(s.store, s.evidence).FindingHistory(ctx, actor, id, after)
}
