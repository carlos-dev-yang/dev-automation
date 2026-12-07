package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"time"
)

// WithAdvisoryWait limits one transport call's wait, not execution authority.
func WithAdvisoryWait() ManagedOption {
	return func(s *Service) { s.advisoryWait = 20 * time.Second }
}

func (s *Service) advisoryCheck(ctx context.Context, req Request, principal Principal) (any, error) {
	if req.Guide != nil || req.Read != nil {
		return nil, domain.ErrInvalidRequest
	}
	var body struct {
		CheckID string `json:"check_id"`
	}
	if err := domain.DecodeStrict(req.Payload, &body); err != nil {
		return nil, err
	}
	receipt, err := s.kernel.RequestAdvisoryCheck(ctx, principal.AttemptToken, req.ProjectID, req.CommandID, body.CheckID)
	if err == nil && receipt.Status == "pending" && s.wake != nil {
		s.wake()
	}
	if err == nil && s.advisoryWait > 0 {
		return s.waitAdvisory(ctx, req, principal, body.CheckID, receipt)
	}
	return receipt, err
}

func (s *Service) waitAdvisory(ctx context.Context, req Request, principal Principal, check string, receipt domain.AdvisoryCheck) (domain.AdvisoryCheck, error) {
	deadline := time.NewTimer(s.advisoryWait)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for receipt.Status == "pending" || receipt.Status == "executing" {
		select {
		case <-ctx.Done():
			return receipt, ctx.Err()
		case <-deadline.C:
			return receipt, nil
		case <-ticker.C:
			var err error
			receipt, err = s.kernel.RequestAdvisoryCheck(ctx, principal.AttemptToken, req.ProjectID, req.CommandID, check)
			if err != nil {
				return receipt, err
			}
		}
	}
	return receipt, nil
}
