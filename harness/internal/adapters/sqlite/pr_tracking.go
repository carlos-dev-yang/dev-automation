package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) ReadPRRepository(ctx context.Context, project, remote string) (domain.PRRepositoryRecord, error) {
	var r domain.PRRepositoryRecord
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM pr_repositories WHERE project_id=? AND remote_id=?", project, remote).Scan(&raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if r.Registration.ProjectID != project || r.Registration.RemoteID != remote {
		return r, domain.ErrConflict
	}
	return r, nil
}
func (t *transaction) InsertPRRepository(ctx context.Context, r domain.PRRepositoryRecord) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO pr_repositories(project_id,remote_id,record_json) VALUES(?,?,?)", r.Registration.ProjectID, r.Registration.RemoteID, string(raw))
	return mapError(err)
}
func (t *transaction) ReadPRLink(ctx context.Context, run domain.RunID) (domain.PRLink, error) {
	var r domain.PRLink
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM pr_links WHERE run_id=?", run).Scan(&raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	if r.RunID != run {
		return r, domain.ErrConflict
	}
	return r, nil
}
func (t *transaction) InsertPRLink(ctx context.Context, r domain.PRLink) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO pr_links(run_id,project_id,remote_id,record_json) VALUES(?,?,?,?)", r.RunID, r.Repository.Registration.ProjectID, r.Repository.Registration.RemoteID, string(raw))
	return mapError(err)
}
func scanPRObservation(row scanner) (domain.PRObservationReceipt, error) {
	var r domain.PRObservationReceipt
	var raw string
	var sequence int64
	if err := row.Scan(&sequence, &raw); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
		return r, err
	}
	r.Sequence = sequence
	return r, nil
}
func (t *transaction) ReadPRObservation(ctx context.Context, run domain.RunID, command string) (domain.PRObservationReceipt, error) {
	r, err := scanPRObservation(t.tx.QueryRowContext(ctx, "SELECT sequence,record_json FROM pr_observations WHERE run_id=? AND command_id=?", run, command))
	if err == nil && (r.RunID != run || r.Command.CommandID != command) {
		return r, domain.ErrConflict
	}
	return r, err
}
func (t *transaction) InsertPRObservation(ctx context.Context, r domain.PRObservationReceipt) (int64, error) {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return 0, err
	}
	result, err := t.tx.ExecContext(ctx, "INSERT INTO pr_observations(run_id,command_id,record_json) VALUES(?,?,?)", r.RunID, r.Command.CommandID, string(raw))
	if err != nil {
		return 0, mapError(err)
	}
	return result.LastInsertId()
}
func (t *transaction) PRObservationPage(ctx context.Context, run domain.RunID, after int64) ([]domain.PRObservationReceipt, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT sequence,record_json FROM pr_observations WHERE run_id=? AND sequence>? ORDER BY sequence LIMIT 100", run, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.PRObservationReceipt{}
	for rows.Next() {
		r, err := scanPRObservation(rows)
		if err != nil {
			return nil, err
		}
		if r.RunID != run {
			return nil, domain.ErrConflict
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
