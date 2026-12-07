package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

type Snapshot struct {
	Path      string   `json:"path"`
	CommonDir string   `json:"common_dir"`
	OID       string   `json:"oid"`
	Branch    string   `json:"branch"`
	Dirty     bool     `json:"dirty"`
	Ignored   []string `json:"ignored"`
}

func (c *Client) Snapshot(ctx context.Context, repo string) (Snapshot, error) {
	var result Snapshot
	path, common, err := c.identity(ctx, repo)
	if err != nil {
		return result, err
	}
	result.Path = path
	result.CommonDir = common
	result.OID, err = c.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return result, err
	}
	branch, err := c.command(ctx, "git-read-branch:"+randomKey(), repo, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		return result, err
	}
	if branch.ExitCode == 0 {
		result.Branch = strings.TrimSpace(string(branch.Stdout))
	} else if branch.ExitCode != 1 {
		return result, domain.ErrConflict
	}
	status, err := c.read(ctx, repo, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return result, err
	}
	result.Dirty = len(status) > 0
	ignored, err := c.read(ctx, repo, "ls-files", "--others", "--ignored", "--exclude-standard", "-z")
	if err != nil {
		return result, err
	}
	result.Ignored = []string{}
	if len(ignored) > 0 {
		if ignored[len(ignored)-1] != 0 {
			return result, domain.ErrEvidenceUnavailable
		}
		result.Ignored = strings.Split(string(ignored[:len(ignored)-1]), "\x00")
	}
	after, err := c.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return result, err
	}
	if after != result.OID {
		return result, domain.ErrConflict
	}
	return result, nil
}
