package sqlite

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func scanEvolutionCase(row scanner) (domain.EvolutionCase, error) {
	var r domain.EvolutionCase
	var raw string
	if err := row.Scan(&raw); err != nil {
		return r, mapError(err)
	}
	err := domain.DecodeStrict([]byte(raw), &r)
	return r, err
}
func (t *transaction) FindEvolutionCase(ctx context.Context, project, command string) (domain.EvolutionCase, error) {
	return scanEvolutionCase(t.tx.QueryRowContext(ctx, "SELECT record_json FROM cases WHERE project_id=? AND command_id=?", project, command))
}
func (t *transaction) ReadEvolutionCase(ctx context.Context, id string) (domain.EvolutionCase, error) {
	return scanEvolutionCase(t.tx.QueryRowContext(ctx, "SELECT record_json FROM cases WHERE id=?", id))
}
func (t *transaction) InsertEvolutionCase(ctx context.Context, c domain.EvolutionCase) error {
	raw, err := domain.EncodeStrict(c)
	if err != nil {
		return err
	}
	if len(raw) > 1<<20 {
		return domain.ErrInvalidRequest
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO cases(id,project_id,command_id,finding_id,finding_version,input_id,record_json) VALUES(?,?,?,?,?,?,?)", c.ID, c.ProjectID, c.CommandID, c.Finding.ID, c.Finding.Version, c.Input.ID, string(raw))
	return mapError(err)
}
func (t *transaction) RelatedCasePage(ctx context.Context, project, proposal, after string) (domain.CasePage, error) {
	page := domain.CasePage{Cases: []domain.EvolutionCase{}, NextID: after}
	rows, err := t.tx.QueryContext(ctx, `SELECT c.record_json FROM cases c JOIN proposal_findings p ON c.finding_id=p.finding_id AND c.finding_version=p.finding_version WHERE c.project_id=? AND p.proposal_id=? AND c.id>? ORDER BY c.id LIMIT 4`, project, proposal, after)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanEvolutionCase(rows)
		if err != nil {
			return page, err
		}
		if len(page.Cases) == 3 {
			page.HasMore = true
			break
		}
		page.Cases = append(page.Cases, c)
		page.NextID = c.ID
	}
	return page, rows.Err()
}
