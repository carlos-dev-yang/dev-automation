package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanFeedback(row scanner) (domain.FeedbackRecord, error) {
	var raw string
	if err := row.Scan(&raw); err != nil {
		return domain.FeedbackRecord{}, mapError(err)
	}
	var record domain.FeedbackRecord
	err := domain.DecodeStrict([]byte(raw), &record)
	return record, err
}
func (t *transaction) FindFeedback(ctx context.Context, project, source, command string) (domain.FeedbackRecord, error) {
	return scanFeedback(t.tx.QueryRowContext(ctx, "SELECT record_json FROM feedback WHERE project_id=? AND source_key=? AND command_id=?", project, source, command))
}
func (t *transaction) ReadFeedback(ctx context.Context, id string) (domain.FeedbackRecord, error) {
	return scanFeedback(t.tx.QueryRowContext(ctx, "SELECT record_json FROM feedback WHERE id=?", id))
}
func (t *transaction) InsertFeedback(ctx context.Context, source string, r domain.FeedbackRecord) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO feedback(id,project_id,source_key,command_id,record_json) VALUES(?,?,?,?,?)", r.ID, r.ProjectID, source, r.CommandID, string(raw))
	return mapError(err)
}

func (t *transaction) MarkFeedbackTriaged(ctx context.Context, id string) error {
	r, err := t.ReadFeedback(ctx, id)
	if err != nil {
		return err
	}
	if r.Status != "untriaged" {
		return domain.ErrConflict
	}
	r.Status = "triaged"
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, "UPDATE feedback SET record_json=? WHERE id=?", string(raw), id)
	return changed(result, err)
}
