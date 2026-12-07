package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
	"strings"
)

func (c *Client) ChangedPaths(ctx context.Context, repo, base, head string) ([]string, error) {
	if !ValidOID(base) || !ValidOID(head) {
		return nil, domain.ErrInvalidRequest
	}
	ancestry, err := c.command(ctx, "git-read-ancestor:"+randomKey(), repo, "merge-base", "--is-ancestor", base, head)
	if err != nil {
		return nil, err
	}
	if ancestry.ExitCode != 0 {
		return nil, domain.ErrConflict
	}
	raw, err := c.read(ctx, repo, "diff", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", "--name-only", "--no-renames", "-z", base, head, "--")
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return []string{}, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, domain.ErrEvidenceUnavailable
	}
	paths := strings.Split(string(raw[:len(raw)-1]), "\x00")
	for _, p := range paths {
		if !domain.ValidSourcePath(p) {
			return nil, domain.ErrUnauthorized
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}
