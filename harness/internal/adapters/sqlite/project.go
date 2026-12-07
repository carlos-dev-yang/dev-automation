package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const projectSQL = `SELECT p.id,p.owner,p.repo_id,r.root,r.common_dir,p.stable_ref,p.workspace_root,p.created_at FROM projects p JOIN repositories r ON r.id=p.repo_id WHERE p.id=?`

func scanProject(row scanner) (domain.Project, error) {
	var p domain.Project
	err := row.Scan(&p.ID, &p.Owner, &p.RepoID, &p.RepoPath, &p.CommonDir, &p.StableRef, &p.WorkspaceRoot, &p.CreatedAt)
	return p, mapError(err)
}
func (s *Store) ReadProject(ctx context.Context, id string) (domain.Project, error) {
	return scanProject(s.db.QueryRowContext(ctx, projectSQL, id))
}
func (t *transaction) ReadProject(ctx context.Context, id string) (domain.Project, error) {
	return scanProject(t.tx.QueryRowContext(ctx, projectSQL, id))
}
func (t *transaction) InsertProject(ctx context.Context, p domain.Project) error {
	if _, err := t.tx.ExecContext(ctx, `INSERT INTO repositories(id,root,common_dir) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`, p.RepoID, p.RepoPath, p.CommonDir); err != nil {
		return mapError(err)
	}
	var root, common string
	if err := t.tx.QueryRowContext(ctx, `SELECT root,common_dir FROM repositories WHERE id=?`, p.RepoID).Scan(&root, &common); err != nil {
		return mapError(err)
	}
	if root != p.RepoPath || common != p.CommonDir {
		return domain.ErrConflict
	}
	_, err := t.tx.ExecContext(ctx, `INSERT INTO projects(id,owner,repo_id,stable_ref,workspace_root,created_at) VALUES(?,?,?,?,?,?)`, p.ID, p.Owner, p.RepoID, p.StableRef, p.WorkspaceRoot, p.CreatedAt)
	return mapError(err)
}
