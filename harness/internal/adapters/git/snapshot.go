package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
	"strings"
)

type Snapshot struct {
	ChangedPaths []string `json:"changed_paths"`
	Path         string   `json:"path"`
	CommonDir    string   `json:"common_dir"`
	OID          string   `json:"oid"`
	Branch       string   `json:"branch"`
	Dirty        bool     `json:"dirty"`
	Ignored      []string `json:"ignored"`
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
	result.ChangedPaths, err = statusPaths(status)
	if err != nil {
		return result, err
	}
	ignored, err := c.read(ctx, repo, "ls-files", "--others", "--ignored", "--directory", "--exclude-standard", "-z")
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

// Porcelain v1 -z reports the destination first and a second NUL field for a
// rename/copy source. Both index and worktree columns participate in scope.
func statusPaths(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, domain.ErrEvidenceUnavailable
	}
	fields := strings.Split(string(raw[:len(raw)-1]), "\x00")
	paths := []string{}
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if len(field) < 4 || field[2] != ' ' || !strings.ContainsRune(" MADRCUT?", rune(field[0])) || !strings.ContainsRune(" MADRCUT?", rune(field[1])) {
			return nil, domain.ErrEvidenceUnavailable
		}
		path := field[3:]
		if !domain.ValidSourcePath(path) {
			return nil, domain.ErrUnauthorized
		}
		paths = append(paths, path)
		if strings.ContainsAny(field[:2], "RC") {
			i++
			if i >= len(fields) || !domain.ValidSourcePath(fields[i]) {
				return nil, domain.ErrEvidenceUnavailable
			}
			paths = append(paths, fields[i])
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}
