package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) publicationAdmin(ctx context.Context, action string, r *EvolutionRequest, actor string) (any, error) {
	if r.ReplayStart != nil || r.ReplayPlan != nil || r.Case != nil || r.Review != nil || r.Proposal != nil || r.ProjectID != "" || r.AfterID != "" || r.AfterVersion != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "activate-publication" {
		if r.ID != "" || r.Publication != nil || r.PublicationResume != nil || r.PublicationActivation == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ActivatePublication(ctx, actor, *r.PublicationActivation)
	}
	if action == "resume-publication" {
		if r.ID != "" || r.Publication != nil || r.PublicationActivation != nil || r.PublicationResume == nil {
			return nil, domain.ErrInvalidRequest
		}
		result, err := s.kernel.ResumePublication(ctx, actor, *r.PublicationResume)
		if err == nil && s.wake != nil {
			s.wake()
		}
		return result, err
	}
	if r.PublicationActivation != nil || r.PublicationResume != nil {
		return nil, domain.ErrInvalidRequest
	}
	if action == "publish-improvement" {
		if r.ID != "" || r.Publication == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.PublishImprovement(ctx, actor, *r.Publication)
	}
	if r.ID == "" || r.Publication != nil {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.ReadPublication(ctx, actor, r.ID)
}
