package workspace

import (
	"context"
	"os"
	"path/filepath"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ProjectInspector struct{ git *gitadapter.Client }

func NewProjectInspector(git *gitadapter.Client) *ProjectInspector {
	return &ProjectInspector{git: git}
}
func (p *ProjectInspector) InspectProject(ctx context.Context, r domain.ProjectRegistration) (domain.Project, error) {
	if !r.Valid() {
		return domain.Project{}, domain.ErrInvalidRequest
	}
	source, err := p.git.Snapshot(ctx, r.RepoPath)
	if err != nil {
		return domain.Project{}, err
	}
	if _, err := p.git.ResolveReference(ctx, source.Path, r.StableRef); err != nil {
		return domain.Project{}, err
	}
	root, err := filepath.EvalSymlinks(r.WorkspaceRoot)
	if err != nil {
		return domain.Project{}, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return domain.Project{}, err
	}
	if !info.IsDir() {
		return domain.Project{}, domain.ErrInvalidRequest
	}
	for _, owned := range []string{source.Path, source.CommonDir} {
		overlap, err := physicalOverlap(root, owned)
		if err != nil {
			return domain.Project{}, err
		}
		if overlap {
			return domain.Project{}, domain.ErrConflict
		}
	}
	return domain.Project{ID: r.ID, RepoID: r.RepoID, RepoPath: source.Path, CommonDir: source.CommonDir, StableRef: r.StableRef, WorkspaceRoot: root}, nil
}

// Compare filesystem identities as well as paths, including case-insensitive volumes.
func physicalOverlap(a, b string) (bool, error) {
	contained, err := physicalContains(a, b)
	if err != nil || contained {
		return contained, err
	}
	return physicalContains(b, a)
}
func physicalContains(parent, child string) (bool, error) {
	parentInfo, err := os.Stat(parent)
	if err != nil {
		return false, err
	}
	for current := child; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil {
			return false, err
		}
		if os.SameFile(parentInfo, info) {
			return true, nil
		}
		if filepath.Dir(current) == current {
			return false, nil
		}
	}
}

func (p *ProjectInspector) ExploreGoal(ctx context.Context, project domain.Project, text string) (domain.ScopeReview, error) {
	return p.git.ExploreGoal(ctx, project, text)
}
