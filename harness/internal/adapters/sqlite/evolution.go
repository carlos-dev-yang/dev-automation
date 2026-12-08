package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanEvolutionFinding(row scanner) (domain.EvolutionFinding, error) {
	var r domain.EvolutionFinding
	var raw string
	if err := row.Scan(&raw); err != nil {
		return r, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) ReadEvolutionFinding(ctx context.Context, id string) (domain.EvolutionFinding, error) {
	return scanEvolutionFinding(t.tx.QueryRowContext(ctx, "SELECT record_json FROM findings WHERE id=?", id))
}

func (t *transaction) BlockingSkillFinding(ctx context.Context, run domain.RunID) (domain.EvolutionFinding, error) {
	return scanEvolutionFinding(t.tx.QueryRowContext(ctx, `SELECT record_json FROM findings WHERE json_extract(record_json,'$.source.run_id')=? AND json_extract(record_json,'$.status')='confirmed' AND json_extract(record_json,'$.confirmed_cause')='skill' ORDER BY id LIMIT 1`, run))
}
func (t *transaction) FindEvolutionFinding(ctx context.Context, kind, id string) (domain.EvolutionFinding, error) {
	return scanEvolutionFinding(t.tx.QueryRowContext(ctx, "SELECT record_json FROM findings WHERE source_kind=? AND source_id=?", kind, id))
}
func (t *transaction) InsertEvolutionFinding(ctx context.Context, r domain.EvolutionFinding) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO findings(id,project_id,source_kind,source_id,version,record_json) VALUES(?,?,?,?,?,?)", r.ID, r.ProjectID, r.SourceKind, r.SourceID, r.Version, string(raw))
	return mapError(err)
}
func (t *transaction) CASEvolutionFinding(ctx context.Context, r domain.EvolutionFinding, expected int64) error {
	if r.Version != expected+1 {
		return domain.ErrConflict
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, "UPDATE findings SET version=?,record_json=? WHERE id=? AND version=? AND project_id=? AND source_kind=? AND source_id=?", r.Version, string(raw), r.ID, expected, r.ProjectID, r.SourceKind, r.SourceID)
	return changed(result, err)
}
func (t *transaction) ReadFindingReview(ctx context.Context, id, command string) (domain.FindingReview, error) {
	var r domain.FindingReview
	var raw string
	if err := t.tx.QueryRowContext(ctx, "SELECT record_json FROM finding_reviews WHERE finding_id=? AND command_id=?", id, command).Scan(&raw); err != nil {
		return r, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) InsertFindingReview(ctx context.Context, r domain.FindingReview) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO finding_reviews(finding_id,command_id,result_version,record_json) VALUES(?,?,?,?)", r.FindingID, r.Command.CommandID, r.Result.Version, string(raw))
	return mapError(err)
}

func (t *transaction) FindingReviewPage(ctx context.Context, id string, after int64) ([]domain.FindingReview, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT record_json FROM finding_reviews WHERE finding_id=? AND result_version>? ORDER BY result_version LIMIT 5", id, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.FindingReview{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var r domain.FindingReview
		if err := domain.DecodeStrict([]byte(raw), &r); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
func scanImprovementProposal(row scanner) (domain.ImprovementProposal, error) {
	var r domain.ImprovementProposal
	var raw string
	if err := row.Scan(&raw); err != nil {
		return r, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) ReadImprovementProposal(ctx context.Context, id string) (domain.ImprovementProposal, error) {
	return scanImprovementProposal(t.tx.QueryRowContext(ctx, "SELECT record_json FROM proposals WHERE id=?", id))
}
func (t *transaction) FindImprovementProposal(ctx context.Context, project, command string) (domain.ImprovementProposal, error) {
	return scanImprovementProposal(t.tx.QueryRowContext(ctx, "SELECT record_json FROM proposals WHERE project_id=? AND command_id=?", project, command))
}
func (t *transaction) InsertImprovementProposal(ctx context.Context, r domain.ImprovementProposal) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO proposals(id,project_id,command_id,record_json) VALUES(?,?,?,?)", r.ID, r.ProjectID, r.Command.CommandID, string(raw))
	if err != nil {
		return mapError(err)
	}
	for _, ref := range r.Command.Findings {
		if _, err := t.tx.ExecContext(ctx, "INSERT INTO proposal_findings(proposal_id,finding_id,finding_version) VALUES(?,?,?)", r.ID, ref.ID, ref.Version); err != nil {
			return mapError(err)
		}
	}
	return nil
}

// HasPendingSkillReview compares immutable hold/acknowledgment events. Changing
// the causal diagnosis alone cannot acknowledge the interrupted work boundary.
func (t *transaction) HasPendingSkillReview(ctx context.Context, run domain.RunID) (bool, error) {
	var pending bool
	err := t.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events e JOIN finding_reviews f ON f.finding_id=e.payload AND e.entity_id=f.finding_id||':'||f.command_id WHERE e.run_id=? AND e.kind='evolution.finding_reviewed' AND json_extract(f.record_json,'$.command.disposition')='confirmed' AND json_extract(f.record_json,'$.command.cause')='skill' AND e.sequence>COALESCE((SELECT MAX(sequence) FROM events WHERE run_id=? AND kind='skill_review.resumed'),0))`, run, run).Scan(&pending)
	return pending, mapError(err)
}
