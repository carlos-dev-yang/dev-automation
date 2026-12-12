package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

// ExploreGoal searches committed text only. A literal quotation identifies the old wording
// without granting access to arbitrary paths or interpreting a regular expression.
func (c *Client) ExploreGoal(ctx context.Context, p domain.Project, text string) (domain.ScopeReview, error) {
	empty := domain.AssessScope(text, nil)
	_, common, err := c.identity(ctx, p.RepoPath)
	if err != nil {
		return empty, err
	}
	if common != p.CommonDir {
		return empty, domain.ErrConflict
	}
	oid, err := c.ResolveReference(ctx, p.RepoPath, p.StableRef)
	if err != nil {
		return empty, err
	}
	empty.OID = oid
	needle := ""
	for _, q := range []string{"\"", "`", "'"} {
		_, tail, found := strings.Cut(text, q)
		if found {
			if v, _, ok := strings.Cut(tail, q); ok {
				needle = v
				break
			}
		}
	}
	if strings.TrimSpace(needle) == "" || strings.ContainsAny(needle, "\r\n\x00") {
		return empty, nil
	}
	out, err := c.command(ctx, "git-read:"+randomKey(), p.RepoPath, "--no-replace-objects", "grep", "-I", "-l", "-z", "-F", "-e", needle, oid, "--")
	if err != nil {
		return empty, err
	}
	if out.ExitCode == 1 {
		return empty, nil
	}
	if out.ExitCode != 0 {
		return empty, domain.ErrEvidenceUnavailable
	}
	var paths []string
	for _, name := range strings.Split(strings.TrimSuffix(string(out.Stdout), "\x00"), "\x00") {
		path, ok := strings.CutPrefix(name, oid+":")
		if !ok || !domain.ValidSourcePath(path) {
			return empty, domain.ErrConflict
		}
		paths = append(paths, path)
	}
	scope := domain.AssessScope(text, paths)
	scope.OID = oid
	return scope, nil
}
