package sqlite

import (
	"context"
	"database/sql"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const runColumns = `r.id,r.status,r.version,r.plan_revision,r.wait_reason,r.cancel_requested,r.created_at,i.input_hash,i.request_json,r.trust_sources_json,coalesce(r.parent_run_id,''),r.improvement_json,coalesce(r.improvement_proposal_id,'')`
const runJoin = ` FROM runs r JOIN intakes i ON i.run_id=r.id`

func scanRun(row *sql.Row) (domain.Run, error) {
	var r domain.Run
	var raw, sources, improvement, proposalID string
	if err := row.Scan(&r.ID, &r.Status, &r.Version, &r.PlanRevision, &r.WaitReason, &r.CancelRequested, &r.CreatedAt, &r.InputHash, &raw, &sources, &r.ParentRunID, &improvement, &proposalID); err != nil {
		return r, mapError(err)
	}
	if err := domain.DecodeStrict([]byte(raw), &r.Request); err != nil {
		return r, err
	}
	if !parentMatchesIntake(r) {
		return domain.Run{}, domain.ErrConflict
	}
	if err := domain.DecodeStrict([]byte(improvement), &r.Improvement); err != nil {
		return r, err
	}
	if !r.ValidImprovement() || (r.Improvement == nil && proposalID != "") || (r.Improvement != nil && r.Improvement.Proposal.ID != proposalID) {
		return domain.Run{}, domain.ErrConflict
	}
	if err := domain.DecodeStrict([]byte(sources), &r.TrustSources); err != nil {
		return r, err
	}
	return r, nil
}
func (s *Store) ReadRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	return scanRun(s.db.QueryRowContext(ctx, "SELECT "+runColumns+runJoin+" WHERE r.id=?", id))
}
func (t *transaction) ReadRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	return scanRun(t.tx.QueryRowContext(ctx, "SELECT "+runColumns+runJoin+" WHERE r.id=?", id))
}
func (t *transaction) FindIntake(ctx context.Context, scope, key string) (domain.Run, error) {
	return scanRun(t.tx.QueryRowContext(ctx, "SELECT "+runColumns+runJoin+" WHERE i.scope=? AND i.external_key=?", scope, key))
}
func (t *transaction) InsertRun(ctx context.Context, r domain.Run) error {
	if !parentMatchesIntake(r) || !r.ValidImprovement() {
		return domain.ErrConflict
	}
	raw, err := domain.EncodeStrict(r.Request)
	if err != nil {
		return err
	}
	sources, err := domain.EncodeStrict(r.TrustSources)
	if err != nil {
		return err
	}
	improvement, err := domain.EncodeStrict(r.Improvement)
	if err != nil {
		return err
	}
	var proposalID string
	if r.Improvement != nil {
		proposalID = r.Improvement.Proposal.ID
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO runs(id,status,version,plan_revision,wait_reason,cancel_requested,created_at,trust_sources_json,parent_run_id,improvement_json,improvement_proposal_id) VALUES(?,?,?,?,?,?,?,?,NULLIF(?,''),?,NULLIF(?,''))`, r.ID, r.Status, r.Version, r.PlanRevision, r.WaitReason, r.CancelRequested, r.CreatedAt, string(sources), r.ParentRunID, string(improvement), proposalID)
	if err != nil {
		return mapError(err)
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO intakes(run_id,scope,external_key,input_hash,request_json) VALUES(?,?,?,?,?)`, r.ID, r.Request.Scope(), r.Request.ExternalKey, r.InputHash, string(raw))
	return mapError(err)
}

func parentMatchesIntake(r domain.Run) bool {
	if r.Request.BudgetParent == nil {
		return r.ParentRunID == ""
	}
	return r.Request.BudgetParent.Valid() && r.ParentRunID == r.Request.BudgetParent.RunID
}
func (t *transaction) CASRun(ctx context.Context, r domain.Run, expected int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE runs SET status=?,version=version+1,plan_revision=?,wait_reason=?,cancel_requested=? WHERE id=? AND version=?`, r.Status, r.PlanRevision, r.WaitReason, r.CancelRequested, r.ID, expected)
	return changed(result, err)
}
func changed(result sql.Result, err error) error {
	if err != nil {
		return mapError(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (t *transaction) AppendEvent(ctx context.Context, e domain.Event) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO events(run_id,kind,entity_id,payload,created_at) VALUES(?,?,?,?,?)`, e.RunID, e.Kind, e.EntityID, e.Payload, e.CreatedAt)
	return mapError(err)
}
func (s *Store) Events(ctx context.Context, id domain.RunID, after int64) ([]domain.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT sequence,run_id,kind,entity_id,payload,created_at FROM events WHERE run_id=? AND sequence>? ORDER BY sequence LIMIT 1000`, id, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []domain.Event{}
	for rows.Next() {
		var e domain.Event
		if err := rows.Scan(&e.Sequence, &e.RunID, &e.Kind, &e.EntityID, &e.Payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (t *transaction) DeliveryHistory(ctx context.Context, id domain.AttemptID) ([]domain.Delivery, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT payload FROM events WHERE entity_id=? AND kind IN ('mcp.guide','mcp.read') ORDER BY sequence", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Delivery
	for rows.Next() {
		var raw string
		var d domain.Delivery
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := domain.DecodeStrict([]byte(raw), &d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (t *transaction) CheckpointEvent(ctx context.Context, id domain.RunID, kind string) (string, error) {
	var data string
	err := t.tx.QueryRowContext(ctx, "SELECT payload FROM events WHERE run_id=? AND kind=? ORDER BY sequence DESC LIMIT 1", id, "checkpoint."+kind).Scan(&data)
	return data, mapError(err)
}
