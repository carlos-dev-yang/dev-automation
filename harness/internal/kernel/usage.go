package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) validateCollectedUsage(ctx context.Context, result domain.CollectedResult) error {
	if !result.Usage.Valid() {
		return domain.ErrInvalidRequest
	}
	if result.Usage == (domain.ExecutionUsage{}) {
		return nil
	}
	if result.TranscriptRef == "" {
		return domain.ErrEvidenceUnavailable
	}
	var ref domain.ArtifactRef
	if err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		ref, err = tx.ReadArtifact(ctx, result.TranscriptRef)
		return err
	}); err != nil {
		return err
	}
	return s.verifyEvidence(ctx, ref)
}

type AttemptUsage struct {
	AttemptID  domain.AttemptID      `json:"attempt_id"`
	Role       string                `json:"role"`
	Status     domain.AttemptStatus  `json:"status"`
	Usage      domain.ExecutionUsage `json:"usage"`
	Transcript domain.ArtifactRef    `json:"transcript"`
}

// ReadUsage excludes execution tokens, private transcript text and worker claims.
// Active/unobserved Attempts remain explicit unknown rows, not free executions.
func (s *Service) ReadUsage(ctx context.Context, id domain.RunID, actor string) ([]AttemptUsage, error) {
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if actor == "" || run.Request.Actor != actor {
		return nil, domain.ErrUnauthorized
	}
	attempts, err := s.store.Attempts(ctx, id)
	if err != nil {
		return nil, err
	}
	rows := make([]AttemptUsage, 0, len(attempts))
	for _, a := range attempts {
		row := AttemptUsage{AttemptID: a.ID, Role: a.Role, Status: a.Status, Usage: a.Usage}
		if a.TranscriptRef != "" {
			if err := s.store.Transact(ctx, func(tx ports.StateTx) error {
				var err error
				row.Transcript, err = tx.ReadArtifact(ctx, a.TranscriptRef)
				return err
			}); err != nil {
				return nil, err
			}
			if err := s.verifyEvidence(ctx, row.Transcript); err != nil {
				return nil, err
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
