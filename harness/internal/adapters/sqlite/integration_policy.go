package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanIntegrationPolicy(row scanner, project, remote string) (domain.IntegrationPolicyRecord, error) {
	var result domain.IntegrationPolicyRecord
	var raw, command string
	var revision int64
	if err := row.Scan(&revision, &command, &raw); err != nil {
		return result, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &result); err != nil {
		return result, err
	}
	if !result.Valid() || result.Revision != revision || result.Command.CommandID != command || result.Command.ProjectID != project || result.Command.RemoteID != remote {
		return domain.IntegrationPolicyRecord{}, domain.ErrConflict
	}
	return result, nil
}
func (t *transaction) ReadIntegrationPolicy(ctx context.Context, q domain.IntegrationPolicyQuery) (domain.IntegrationPolicyRecord, error) {
	if !q.Valid() {
		return domain.IntegrationPolicyRecord{}, domain.ErrInvalidRequest
	}
	if q.Revision == 0 {
		return scanIntegrationPolicy(t.tx.QueryRowContext(ctx, `SELECT revision,command_id,record_json FROM integration_policies WHERE project_id=? AND remote_id=? ORDER BY revision DESC LIMIT 1`, q.ProjectID, q.RemoteID), q.ProjectID, q.RemoteID)
	}
	return scanIntegrationPolicy(t.tx.QueryRowContext(ctx, `SELECT revision,command_id,record_json FROM integration_policies WHERE project_id=? AND remote_id=? AND revision=?`, q.ProjectID, q.RemoteID, q.Revision), q.ProjectID, q.RemoteID)
}
func (t *transaction) FindIntegrationPolicyCommand(ctx context.Context, project, remote, command string) (domain.IntegrationPolicyRecord, error) {
	return scanIntegrationPolicy(t.tx.QueryRowContext(ctx, `SELECT revision,command_id,record_json FROM integration_policies WHERE project_id=? AND remote_id=? AND command_id=?`, project, remote, command), project, remote)
}
func (t *transaction) InsertIntegrationPolicy(ctx context.Context, r domain.IntegrationPolicyRecord) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	c := r.Command
	result, err := t.tx.ExecContext(ctx, `INSERT INTO integration_policies(project_id,remote_id,revision,command_id,record_json) SELECT ?,?,?,?,? WHERE COALESCE((SELECT MAX(revision) FROM integration_policies WHERE project_id=? AND remote_id=?),0)=?`, c.ProjectID, c.RemoteID, r.Revision, c.CommandID, string(raw), c.ProjectID, c.RemoteID, c.ExpectedRevision)
	return changed(result, mapError(err))
}
