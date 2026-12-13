package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

// ExploreGoal searches committed text only. A literal quotation identifies the old wording
// without granting access to arbitrary paths or interpreting a regular expression.
func (c *Client) ExploreGoal(ctx context.Context, p domain.Project, text string) (domain.ScopeReview, error) {
	empty := domain.AssessScope("", nil)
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
	named, err := c.namedFiles(ctx, p.RepoPath, oid, text)
	if err != nil {
		return empty, err
	}
	if len(named) > 0 {
		scope := domain.AssessScope("", named)
		scope.OID = oid
		return scope, nil
	}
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
	scope := domain.AssessScope("", paths)
	scope.OID = oid
	return scope, nil
}

// Only exact tracked blob names can determine scope. Never pass user text as
// a Git expression or expand a directory, a symlink, a glob or a submodule.
func (c *Client) namedFiles(ctx context.Context, repo, oid, text string) ([]string, error) {
	names := map[string]bool{}
	args := []string{"--no-replace-objects", "--literal-pathspecs", "ls-tree", "-z", oid, "--"}
	for _, word := range strings.Fields(text) {
		name := strings.Trim(word, ".,;:!?\"'()[]{}<>“”‘’`")
		if !strings.ContainsAny(name, "./") || !domain.ValidSourcePath(name) || names[name] {
			continue
		}
		if len(name) > 1024 || len(names) >= 64 {
			return nil, domain.ErrInvalidRequest
		}
		names[name] = true
		args = append(args, name)
	}
	if len(names) == 0 {
		return nil, nil
	}
	out, err := c.read(ctx, repo, args...)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range strings.Split(string(out), "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		if ok && names[name] && (strings.HasPrefix(meta, "100644 blob ") || strings.HasPrefix(meta, "100755 blob ")) {
			paths = append(paths, name)
		}
	}
	return paths, nil
}
