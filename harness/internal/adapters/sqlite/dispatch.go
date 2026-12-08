package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// DispatchRuns uses keyset pagination to prevent a blocked oldest Run from permanently occupying
// the first scan page. The cursor is disposable; all execution authority is DB.
func (s *Store) DispatchRuns(ctx context.Context, after domain.RunID, limit int) ([]domain.RunID, error) {
	if limit < 1 || limit > 1000 {
		return nil, domain.ErrInvalidRequest
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.id FROM runs r LEFT JOIN post_run_finalizations f ON f.run_id=r.id WHERE r.id>? AND (r.status NOT IN ('done','failed','cancelled') OR (f.run_id IS NOT NULL AND f.status<>'complete') OR EXISTS(SELECT 1 FROM effects e WHERE e.run_id=r.id AND e.kind IN ('local_integrate','git_sync','create_pr','publish_acceptance','merge_pr') AND e.state IN ('pending','executing','unknown'))) ORDER BY r.id LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []domain.RunID{}
	for rows.Next() {
		var id domain.RunID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) RunEffects(ctx context.Context, id domain.RunID) ([]domain.Effect, error) {
	rows, err := s.db.QueryContext(ctx, effectSQL+` WHERE run_id=? AND (state IN ('pending','executing','unknown') OR (kind='prepare_stable_view' AND state='failed')) ORDER BY created_at,id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	effects := []domain.Effect{}
	for rows.Next() {
		e, err := scanEffect(rows)
		if err != nil {
			return nil, err
		}
		effects = append(effects, e)
	}
	return effects, rows.Err()
}
