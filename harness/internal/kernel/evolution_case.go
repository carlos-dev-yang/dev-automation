package kernel

import (
	"context"
	"slices"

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
	sample, err := evolution.New(s.store, s.evidence).ReadCase(ctx, actor, id)
	if err != nil {
		return domain.ReplayReadiness{}, err
	}
	readiness := domain.ReplayReadiness{CaseID: id, Reasons: []string{}}
	if len(sample.Assertions) == 0 || sample.ExternalMode != "none" || !slices.ContainsFunc(s.replayEnvironments, func(e domain.ReplayEnvironment) bool {
		return e.ID == sample.Environment && e.ProjectID == sample.ProjectID && e.ExternalMode == "none"
	}) {
		readiness.Reasons = append(readiness.Reasons, "unsupported_replay_case_or_environment")
		return readiness, domain.ErrUnsupported
	}
	if err := s.verifyEvidence(ctx, sample.Input); err != nil {
		return readiness, err
	}
	readiness.Supported = true
	return readiness, nil
}
