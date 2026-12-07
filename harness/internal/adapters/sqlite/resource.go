package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const resourceSQL = `SELECT id,coalesce(owner_run_id,''),coalesce(owner_project_id,''),coalesce(workspace_id,''),effect_id,kind,ownership,cleanup_phase,state,version,identity_json FROM resources`

func scanResource(row scanner) (domain.Resource, error) {
	var r domain.Resource
	var raw string
	err := row.Scan(&r.ID, &r.OwnerRunID, &r.OwnerProjectID, &r.WorkspaceID, &r.EffectID, &r.Kind, &r.Ownership, &r.CleanupPhase, &r.State, &r.Version, &raw)
	if err != nil {
		return r, mapError(err)
	}
	switch r.Kind {
	case "check_capture":
		r.Check = &domain.CheckCapture{}
		err = domain.DecodeStrict([]byte(raw), r.Check)
	case "stable_view":
		r.StableView = &domain.StableViewRecord{}
		err = domain.DecodeStrict([]byte(raw), r.StableView)
	case "local_execution":
		r.Runtime = &domain.RuntimeSpec{}
		err = domain.DecodeStrict([]byte(raw), r.Runtime)
	default:
		err = domain.DecodeStrict([]byte(raw), &r.Worktree)
	}
	return r, err
}
func (t *transaction) InsertResource(ctx context.Context, r domain.Resource) error {
	var identity any = r.Worktree
	if r.Kind == "check_capture" {
		if r.Check == nil || !r.Check.Valid() {
			return domain.ErrInvalidRequest
		}
		identity = r.Check
	}
	if r.Kind == "stable_view" {
		if r.StableView == nil || !r.StableView.Spec.Valid() || r.StableView.Generation < 0 || r.StableView.Spec.ProjectID != r.OwnerProjectID {
			return domain.ErrInvalidRequest
		}
		identity = r.StableView
	}
	if r.Kind == "local_execution" {
		if r.Runtime == nil || !r.Runtime.Valid() {
			return domain.ErrInvalidRequest
		}
		identity = r.Runtime
	}
	raw, err := domain.EncodeStrict(identity)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO resources(id,owner_run_id,owner_project_id,workspace_id,effect_id,kind,ownership,cleanup_phase,state,version,identity_json) VALUES(?,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),?,?,?,?,?,?,?)`, r.ID, r.OwnerRunID, r.OwnerProjectID, r.WorkspaceID, r.EffectID, r.Kind, r.Ownership, r.CleanupPhase, r.State, r.Version, string(raw))
	return mapError(err)
}
func (t *transaction) ReadResource(ctx context.Context, id string) (domain.Resource, error) {
	return scanResource(t.tx.QueryRowContext(ctx, resourceSQL+" WHERE id=?", id))
}
func (s *Store) ReadResource(ctx context.Context, id string) (domain.Resource, error) {
	return scanResource(s.db.QueryRowContext(ctx, resourceSQL+" WHERE id=?", id))
}
func (t *transaction) ResourceForEffect(ctx context.Context, id domain.EffectID) (domain.Resource, error) {
	return scanResource(t.tx.QueryRowContext(ctx, resourceSQL+" WHERE effect_id=?", id))
}
func (t *transaction) CASResource(ctx context.Context, r domain.Resource, expected int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE resources SET state=?,version=version+1 WHERE id=? AND version=?`, r.State, r.ID, expected)
	return changed(result, err)
}
func (s *Store) Resources(ctx context.Context, id domain.RunID) ([]domain.Resource, error) {
	rows, err := s.db.QueryContext(ctx, resourceSQL+" WHERE owner_run_id=? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Resource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
func (t *transaction) CompleteWorkspacePreparation(ctx context.Context, id domain.WorkspaceID, effect domain.EffectID) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='free',owner_effect_id=NULL WHERE id=? AND reservation='blocked' AND owner_effect_id=? AND generation=0 AND lifecycle='active'`, id, effect)
	return changed(result, err)
}

func (t *transaction) RetireWorkspace(ctx context.Context, id domain.WorkspaceID, run domain.RunID, effect domain.EffectID, generation int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET lifecycle='retiring',reservation='blocked',owner_run_id=NULL,owner_effect_id=?
 WHERE id=? AND created_for_run_id=? AND mode='run_worktree' AND lifecycle='active' AND generation=? AND owner_effect_id IS NULL
 AND (reservation='free' OR owner_run_id=?)
 AND NOT EXISTS(SELECT 1 FROM attempts WHERE workspace_id=? AND (status<>'exited' OR cleanup_complete=0))`, effect, id, run, generation, run, id)
	return changed(result, err)
}
func (t *transaction) MarkWorkspaceRemoved(ctx context.Context, id domain.WorkspaceID, effect domain.EffectID, generation int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET lifecycle='removed',reservation='free',owner_run_id=NULL,owner_effect_id=NULL WHERE id=? AND lifecycle='retiring' AND reservation='blocked' AND owner_effect_id=? AND generation=?`, id, effect, generation)
	return changed(result, err)
}
