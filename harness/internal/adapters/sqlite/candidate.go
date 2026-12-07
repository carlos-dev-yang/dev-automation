package sqlite

import (
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) PutArtifact(ctx context.Context, r domain.ArtifactRef) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	_, err := t.tx.ExecContext(ctx, `INSERT INTO artifacts(id,hash,size) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`, r.ID, r.Hash, r.Size)
	if err != nil {
		return mapError(err)
	}
	stored, err := t.ReadArtifact(ctx, r.ID)
	if err != nil {
		return err
	}
	if stored != r {
		return domain.ErrConflict
	}
	return nil
}
func (t *transaction) ReadArtifact(ctx context.Context, id string) (domain.ArtifactRef, error) {
	var r domain.ArtifactRef
	err := t.tx.QueryRowContext(ctx, `SELECT id,hash,size FROM artifacts WHERE id=?`, id).Scan(&r.ID, &r.Hash, &r.Size)
	return r, mapError(err)
}
func (t *transaction) PutCandidate(ctx context.Context, c domain.Candidate) error {
	raw, err := json.Marshal(c.Target)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO candidates(step_id,attempt_id,plan_revision,generation,target_json,manifest_id,report_id) VALUES(?,?,?,?,?,?,?) ON CONFLICT(step_id) DO UPDATE SET attempt_id=excluded.attempt_id,plan_revision=excluded.plan_revision,generation=excluded.generation,target_json=excluded.target_json,manifest_id=excluded.manifest_id,report_id=excluded.report_id`, c.StepID, c.AttemptID, c.PlanRevision, c.Generation, string(raw), c.Manifest.ID, c.Report.ID)
	return mapError(err)
}

const candidateSQL = `SELECT c.step_id,c.attempt_id,c.plan_revision,c.generation,c.target_json,m.id,m.hash,m.size,r.id,r.hash,r.size FROM candidates c JOIN artifacts m ON m.id=c.manifest_id JOIN artifacts r ON r.id=c.report_id WHERE c.step_id=?`

func scanCandidate(row scanner) (domain.Candidate, error) {
	var c domain.Candidate
	var raw string
	err := row.Scan(&c.StepID, &c.AttemptID, &c.PlanRevision, &c.Generation, &raw, &c.Manifest.ID, &c.Manifest.Hash, &c.Manifest.Size, &c.Report.ID, &c.Report.Hash, &c.Report.Size)
	if err != nil {
		return c, mapError(err)
	}
	err = domain.DecodeStrict([]byte(raw), &c.Target)
	return c, err
}
func (t *transaction) ReadCandidate(ctx context.Context, id domain.StepID) (domain.Candidate, error) {
	return scanCandidate(t.tx.QueryRowContext(ctx, candidateSQL, id))
}
func (s *Store) ReadCandidate(ctx context.Context, id domain.StepID) (domain.Candidate, error) {
	return scanCandidate(s.db.QueryRowContext(ctx, candidateSQL, id))
}
