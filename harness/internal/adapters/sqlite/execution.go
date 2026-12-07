package sqlite

import (
	"context"
	"database/sql"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) InsertPlan(ctx context.Context, p domain.PlanRecord) error {
	b, err := domain.EncodeStrict(p.Plan)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO execution_plans(run_id,revision,plan_json) VALUES(?,?,?)", p.RunID, p.Revision, string(b))
	return mapError(err)
}
func (t *transaction) ReadPlan(ctx context.Context, id domain.RunID, revision int64) (domain.PlanRecord, error) {
	p := domain.PlanRecord{RunID: id, Revision: revision}
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT plan_json FROM execution_plans WHERE run_id=? AND revision=?", id, revision).Scan(&raw); err != nil {
		return p, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &p.Plan)
	return p, err
}
func (t *transaction) InsertStep(ctx context.Context, s domain.Step) error {
	b, err := domain.EncodeStrict(s.Spec)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO steps(id,run_id,plan_revision,version,ordinal,kind,status,spec_json,next_purpose) VALUES(?,?,?,?,?,?,?,?,?)`, s.ID, s.RunID, s.PlanRevision, s.Version, s.Ordinal, s.Spec.Kind, s.Status, string(b), s.NextPurpose)
	return mapError(err)
}
func (t *transaction) ReadStep(ctx context.Context, id domain.StepID) (domain.Step, error) {
	return scanStep(t.tx.QueryRowContext(ctx, stepSQL+" WHERE id=?", id))
}

const stepSQL = `SELECT id,run_id,plan_revision,version,ordinal,status,spec_json,current_attempt_id,current_batch_id,finalizations_allocated,next_purpose FROM steps`

func scanStep(row scanner) (domain.Step, error) {
	var s domain.Step
	var raw string
	err := row.Scan(&s.ID, &s.RunID, &s.PlanRevision, &s.Version, &s.Ordinal, &s.Status, &raw, &s.CurrentAttemptID, &s.CurrentBatchID, &s.FinalizationsAllocated, &s.NextPurpose)
	if err != nil {
		return s, mapError(err)
	}
	err = domain.DecodeStrict([]byte(raw), &s.Spec)
	return s, err
}
func (t *transaction) CASStep(ctx context.Context, s domain.Step, expected int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE steps SET version=version+1,status=?,current_attempt_id=?,current_batch_id=?,finalizations_allocated=?,next_purpose=? WHERE id=? AND version=?`, s.Status, s.CurrentAttemptID, s.CurrentBatchID, s.FinalizationsAllocated, s.NextPurpose, s.ID, expected)
	return changed(result, err)
}
func (s *Store) FindActionCandidates(ctx context.Context, limit int) ([]domain.StepID, error) {
	if limit <= 0 || limit > 1000 {
		return nil, domain.ErrInvalidRequest
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.id FROM steps s JOIN runs r ON r.id=s.run_id WHERE s.status='ready' AND r.status='active' AND r.cancel_requested=0 AND r.plan_revision=s.plan_revision ORDER BY r.created_at,s.ordinal,s.id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.StepID{}
	for rows.Next() {
		var id domain.StepID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}
func (t *transaction) InsertBudget(ctx context.Context, id domain.RunID, b domain.Budget) error {
	_, err := t.tx.ExecContext(ctx, "INSERT INTO budgets(run_id,limit_calls,spent,reserved,gate_reserve) VALUES(?,?,?,?,?)", id, b.Limit, b.Spent, b.Reserved, b.GateReserve)
	return mapError(err)
}
func scanBudget(row *sql.Row) (domain.Budget, error) {
	var b domain.Budget
	err := row.Scan(&b.Limit, &b.Spent, &b.Reserved, &b.GateReserve)
	return b, mapError(err)
}
func (t *transaction) ReadBudget(ctx context.Context, id domain.RunID) (domain.Budget, error) {
	return scanBudget(t.tx.QueryRowContext(ctx, "SELECT limit_calls,spent,reserved,gate_reserve FROM budgets WHERE run_id=?", id))
}
func (s *Store) ReadBudget(ctx context.Context, id domain.RunID) (domain.Budget, error) {
	return scanBudget(s.db.QueryRowContext(ctx, "SELECT limit_calls,spent,reserved,gate_reserve FROM budgets WHERE run_id=?", id))
}
func (t *transaction) WriteBudget(ctx context.Context, id domain.RunID, b domain.Budget) error {
	result, err := t.tx.ExecContext(ctx, "UPDATE budgets SET limit_calls=?,spent=?,reserved=?,gate_reserve=? WHERE run_id=?", b.Limit, b.Spent, b.Reserved, b.GateReserve, id)
	return changed(result, err)
}
func (t *transaction) InsertWorkspace(ctx context.Context, w domain.Workspace) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO workspaces(id,project_id,repo_id,path,mode,lifecycle,reservation,owner_run_id,owner_effect_id,generation,created_for_run_id) VALUES(?,?,?,?,?,?,?,NULLIF(?,''),NULLIF(?,''),?,NULLIF(?,''))`, w.ID, w.ProjectID, w.RepoID, w.Path, w.Mode, w.Lifecycle, w.Reservation, w.OwnerRunID, w.OwnerEffectID, w.Generation, w.CreatedForRunID)
	return mapError(err)
}

const workspaceColumns = `SELECT id,project_id,repo_id,path,mode,lifecycle,reservation,coalesce(owner_run_id,''),coalesce(owner_effect_id,''),generation,coalesce(created_for_run_id,'') FROM workspaces WHERE id=?`

func scanWorkspace(row *sql.Row) (domain.Workspace, error) {
	var w domain.Workspace
	err := row.Scan(&w.ID, &w.ProjectID, &w.RepoID, &w.Path, &w.Mode, &w.Lifecycle, &w.Reservation, &w.OwnerRunID, &w.OwnerEffectID, &w.Generation, &w.CreatedForRunID)
	return w, mapError(err)
}
func (t *transaction) ReadWorkspace(ctx context.Context, id domain.WorkspaceID) (domain.Workspace, error) {
	return scanWorkspace(t.tx.QueryRowContext(ctx, workspaceColumns, id))
}
func (s *Store) ReadWorkspace(ctx context.Context, id domain.WorkspaceID) (domain.Workspace, error) {
	return scanWorkspace(s.db.QueryRowContext(ctx, workspaceColumns, id))
}
func (t *transaction) ReserveWorkspace(ctx context.Context, id domain.WorkspaceID, owner domain.RunID, generation int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='held',owner_run_id=?,generation=generation+1 WHERE id=? AND generation=? AND lifecycle='active' AND reservation='free'`, owner, id, generation)
	return changed(result, err)
}

func (t *transaction) ReadSteps(ctx context.Context, id domain.RunID, revision int64) ([]domain.Step, error) {
	rows, err := t.tx.QueryContext(ctx, stepSQL+" WHERE run_id=? AND plan_revision=? ORDER BY ordinal", id, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Step{}
	for rows.Next() {
		step, err := scanStep(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, step)
	}
	return result, rows.Err()
}
