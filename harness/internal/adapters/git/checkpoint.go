package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"strings"
)

func checkpointPaths(paths, declared []string) error {
	if !domain.ChangesWithinScope(paths, declared) {
		return domain.ErrUnauthorized
	}
	for _, path := range paths {
		name := strings.ToLower(filepath.Base(path))
		for _, part := range strings.Split(strings.ToLower(path), "/") {
			switch part {
			case "node_modules", "dist", "build", ".git", ".cache", "vendor", "coverage":
				return domain.ErrUnauthorized
			}
		}
		if strings.HasPrefix(name, ".env") || strings.Contains(name, "secret") || strings.Contains(name, "credential") || strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key") || strings.HasPrefix(name, "id_rsa") {
			return domain.ErrUnauthorized
		}
	}
	return nil
}

// CheckpointCommit snapshots only declared paths. It never moves HEAD or a
// stable branch. Mixed staged and unstaged versions require owner selection.
func (c *Client) CheckpointCommit(ctx context.Context, s Snapshot, base string, declared []string) (string, error) {
	changed, err := c.ChangedPaths(ctx, s.Path, base, s.OID)
	if err != nil {
		return "", err
	}
	if err := checkpointPaths(append(changed, s.ChangedPaths...), declared); err != nil {
		return "", err
	}

	status, err := c.read(ctx, s.Path, "status", "--porcelain=v1", "--no-renames", "-z", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(status), "\x00") {
		if len(line) > 1 && line[:2] != "??" && line[0] != ' ' && line[1] != ' ' {
			return "", domain.ErrConflict
		}
	}
	args := []string{"--literal-pathspecs", "add", "-A", "--"}
	for _, line := range strings.Split(string(status), "\x00") {
		if len(line) > 3 && (line[0] == ' ' || line[:2] == "??") {
			args = append(args, line[3:])
		}
	}
	if len(args) > 4 {
		if err := checkpointPaths(args[4:], declared); err != nil {
			return "", err
		}
		if err := c.effect(ctx, "checkpoint-index:"+randomKey(), s.Path, args...); err != nil {
			return "", err
		}
	}
	tree, err := c.read(ctx, s.Path, "write-tree")
	if err != nil {
		return "", err
	}
	oid := strings.TrimSpace(string(tree))
	if !ValidOID(oid) {
		return "", domain.ErrConflict
	}
	raw, err := c.read(ctx, s.Path, "-c", "user.name=Harness", "-c", "user.email=checkpoint@localhost", "commit-tree", oid, "-p", base, "-m", "Unverified work checkpoint")
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(string(raw))
	if err := c.CheckCheckpoint(ctx, s.Path, base, commit, declared); err != nil {
		return "", err
	}
	return commit, nil
}

// CheckCheckpoint rejects old history-bearing refs before any network operation.
func (c *Client) CheckCheckpoint(ctx context.Context, repo, base, commit string, declared []string) error {
	if !ValidOID(base) || !ValidOID(commit) {
		return domain.ErrInvalidRequest
	}
	raw, err := c.read(ctx, repo, "--no-replace-objects", "cat-file", "commit", commit)
	if err != nil {
		return err
	}
	headers, body, ok := strings.Cut(string(raw), "\n\n")
	if !ok || body != "Unverified work checkpoint\n" {
		return domain.ErrConflict
	}
	parents := []string{}
	for _, line := range strings.Split(headers, "\n") {
		if strings.HasPrefix(line, "parent ") {
			parents = append(parents, strings.TrimPrefix(line, "parent "))
		}
	}
	if len(parents) != 1 || parents[0] != base {
		return domain.ErrConflict
	}
	paths, err := c.read(ctx, repo, "--no-replace-objects", "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-only", "-z", base, commit, "--")
	if err != nil || len(paths) == 0 {
		return err
	}
	return checkpointPaths(strings.Split(strings.TrimSuffix(string(paths), "\x00"), "\x00"), declared)
}

func (c *Client) VerifyCheckpoint(ctx context.Context, path, oid string) error {
	if !ValidOID(oid) {
		return domain.ErrInvalidRequest
	}
	status, err := c.read(ctx, path, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(status), "\x00") {
		if strings.HasPrefix(line, "?? ") {
			return domain.ErrConflict
		}
	}
	diff, err := c.read(ctx, path, "diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", oid, "--")
	if err != nil || len(diff) != 0 {
		return domain.ErrConflict
	}
	return nil
}

// VerifyRemoteCheckpoint performs an independent fetch without shared objects.
func (c *Client) VerifyRemoteCheckpoint(ctx context.Context, repo, endpoint, ref, oid string) error {
	return c.fetchCheckpoint(ctx, repo, endpoint, ref, oid, false)
}
func (c *Client) RestoreRemoteCheckpoint(ctx context.Context, repo, endpoint, ref, oid string) error {
	return c.fetchCheckpoint(ctx, repo, endpoint, ref, oid, true)
}
func (c *Client) fetchCheckpoint(ctx context.Context, repo, endpoint, ref, oid string, restore bool) error {
	args, err := c.remotePreflight(ctx, repo, endpoint, ref)
	if err != nil {
		return err
	}
	if !ValidOID(oid) {
		return domain.ErrInvalidRequest
	}
	scratch, err := os.MkdirTemp("", "rd-checkpoint-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	format := "sha1"
	if len(oid) == 64 {
		format = "sha256"
	}
	if err := c.effect(ctx, "restore-init:"+randomKey(), scratch, "init", "--bare", "--object-format="+format, "."); err != nil {
		return err
	}
	args = append(args, "fetch", "--no-tags", "--no-write-fetch-head", "--", endpoint, ref+":refs/heads/restored")
	if err := c.effect(ctx, "restore-fetch:"+randomKey(), scratch, args...); err != nil {
		return err
	}
	restored, err := c.ResolveCommit(ctx, scratch, "refs/heads/restored")
	if err != nil || restored != oid {
		return domain.ErrConflict
	}
	if _, err = c.read(ctx, scratch, "fsck", "--connectivity-only", oid); err != nil || !restore {
		return err
	}
	local, err := c.remotePreflight(ctx, repo, scratch, ref)
	if err != nil {
		return err
	}
	local = append(local, "fetch", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", "--", scratch, "refs/heads/restored")
	return c.effect(ctx, "restore-object:"+randomKey(), repo, local...)
}
