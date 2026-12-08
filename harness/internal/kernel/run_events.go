package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) ReadRunEvents(ctx context.Context, id domain.RunID, actor string, query domain.RunEventQuery) (domain.RunEventPage, error) {
	if actor == "" {
		return domain.RunEventPage{}, domain.ErrUnauthorized
	}
	if id == "" || query.AfterSequence < 0 {
		return domain.RunEventPage{}, domain.ErrInvalidRequest
	}
	var page domain.RunEventPage
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		page, err = tx.RunEventPage(ctx, id, query.AfterSequence)
		return err
	})
	if err != nil {
		return domain.RunEventPage{}, err
	}
	return page, nil
}
