package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) RunEventPage(ctx context.Context, id domain.RunID, after int64) (domain.RunEventPage, error) {
	page := domain.RunEventPage{RunID: id, AfterSequence: after, NextSequence: after, Events: []domain.EventNotice{}}
	rows, err := t.tx.QueryContext(ctx, `SELECT sequence,run_id,kind,entity_id,created_at FROM events WHERE run_id=? AND sequence>? ORDER BY sequence LIMIT ?`, id, after, domain.RunEventPageSize+1)
	if err != nil {
		return domain.RunEventPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var e domain.EventNotice
		if err := rows.Scan(&e.Sequence, &e.RunID, &e.Kind, &e.EntityID, &e.CreatedAt); err != nil {
			return domain.RunEventPage{}, err
		}
		if len(page.Events) == domain.RunEventPageSize {
			page.HasMore = true
			break
		}
		page.Events = append(page.Events, e)
		page.NextSequence = e.Sequence
	}
	if err := rows.Err(); err != nil {
		return domain.RunEventPage{}, err
	}
	return page, nil
}
