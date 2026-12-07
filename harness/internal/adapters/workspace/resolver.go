package workspace

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (p *Provider) ResolveStableCommit(ctx context.Context, project domain.Project) (string, error) {
	if project.WorkspaceRoot != p.path {
		return "", domain.ErrUnsupported
	}
	source, err := p.git.Snapshot(ctx, project.RepoPath)
	if err != nil {
		return "", err
	}
	if source.Path != project.RepoPath || source.CommonDir != project.CommonDir {
		return "", domain.ErrConflict
	}
	return p.git.ResolveReference(ctx, project.RepoPath, project.StableRef)
}
