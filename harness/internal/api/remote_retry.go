package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (s *Service) remoteRetryControl(ctx context.Context, action string, r ControlRequest, p Principal) (any, error) {
	if r.Version != 0 || r.DecisionID != "" || r.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "remote_retry_history" {
		return s.kernel.RemoteRetryHistory(ctx, r.RunID, p.Actor)
	}
	if r.RemoteRetry == nil {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RetryRemoteAction(ctx, r.RunID, p.Actor, *r.RemoteRetry)
	if err == nil {
		s.signal()
	}
	return result, err
}
