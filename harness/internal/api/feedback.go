package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) reportFeedback(ctx context.Context, req Request, p Principal) (any, error) {
	if req.Guide != nil || req.Read != nil || len(req.Payload) > 64<<10 {
		return nil, domain.ErrInvalidRequest
	}
	var body domain.FeedbackBody
	if err := domain.DecodeStrict(req.Payload, &body); err != nil {
		return nil, err
	}
	if p.AttemptToken != "" {
		return s.kernel.ReportWorkerFeedback(ctx, p.AttemptToken, req.ProjectID, req.CommandID, body)
	}
	return s.kernel.ReportFeedback(ctx, p.Actor, req.ProjectID, req.CommandID, body)
}
func (s *Service) readFeedback(ctx context.Context, req Request, p Principal) (any, error) {
	r := req.Read
	if r == nil || r.FeedbackID == "" || r.RunID != "" || r.Guide != nil || r.SkillID != "" || r.Path != "" || r.BundleID != "" || req.Guide != nil || len(req.Payload) != 0 {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.ReadFeedback(ctx, r.FeedbackID, p.Actor)
	if err != nil {
		return nil, err
	}
	if req.ProjectID != "" && req.ProjectID != result.ProjectID {
		return nil, domain.ErrUnauthorized
	}
	return result, nil
}
