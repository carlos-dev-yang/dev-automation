package git

import (
	"context"
	"crypto/rand"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"strings"
)

func randomKey() string { return rand.Text() }

type Worktree struct {
	Path, OID, Branch          string
	Detached, Locked, Prunable bool
}

func (c *Client) Worktrees(ctx context.Context, repo string) ([]Worktree, error) {
	data, err := c.read(ctx, repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	result := []Worktree{}
	var current Worktree
	for _, field := range strings.Split(string(data), "\x00") {
		if field == "" {
			if current.Path != "" {
				result = append(result, current)
				current = Worktree{}
			}
			continue
		}
		key, value, _ := strings.Cut(field, " ")
		switch key {
		case "worktree":
			current.Path = value
		case "HEAD":
			current.OID = value
		case "branch":
			current.Branch = value
		case "detached":
			current.Detached = true
		case "locked":
			current.Locked = true
		case "prunable":
			current.Prunable = true
		case "bare":
			return nil, domain.ErrUnsupported
		default:
			return nil, domain.ErrEvidenceUnavailable
		}
	}
	return result, nil
}
func (c *Client) CreateRef(ctx context.Context, key, repo, ref, oid string) error {
	if !ValidOID(oid) {
		return domain.ErrInvalidRequest
	}
	if err := c.directRef(ctx, repo, ref); err != nil {
		return err
	}
	if _, err := c.ResolveCommit(ctx, repo, oid); err != nil {
		return err
	}
	return c.effect(ctx, key, repo, "update-ref", "--no-deref", ref, oid, zeroOID(oid))
}
func (c *Client) AddWorktree(ctx context.Context, key, repo, path, ref string, detached bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return domain.ErrInvalidRequest
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return domain.ErrConflict
	}
	if detached {
		if !ValidOID(ref) {
			return domain.ErrInvalidRequest
		}
	} else if err := c.directRef(ctx, repo, ref); err != nil {
		return err
	}
	args := []string{"worktree", "add"}
	if detached {
		args = append(args, "--detach")
	}
	if !detached {
		ref = strings.TrimPrefix(ref, "refs/heads/")
	}
	args = append(args, "--", path, ref)
	return c.effect(ctx, key, repo, args...)
}
func (c *Client) RemoveWorktree(ctx context.Context, key, repo, path string) error {
	if !filepath.IsAbs(path) {
		return domain.ErrInvalidRequest
	}
	snapshot, err := c.Snapshot(ctx, path)
	if err != nil {
		return err
	}
	_, common, err := c.identity(ctx, repo)
	if err != nil {
		return err
	}
	if snapshot.CommonDir != common || snapshot.Dirty || len(snapshot.Ignored) > 0 {
		return domain.ErrConflict
	}
	// This low-level operation never forces dirty/locked worktrees. The caller must
	// independently prove Run ownership and preservation before invoking it.
	return c.effect(ctx, key, repo, "worktree", "remove", "--", path)
}
func (c *Client) DeleteRef(ctx context.Context, key, repo, ref, expected string) error {
	if !ValidOID(expected) {
		return domain.ErrInvalidRequest
	}
	if err := c.directRef(ctx, repo, ref); err != nil {
		return err
	}
	trees, err := c.Worktrees(ctx, repo)
	if err != nil {
		return err
	}
	for _, tree := range trees {
		if tree.Branch == ref {
			return domain.ErrConflict
		}
	}
	return c.effect(ctx, key, repo, "update-ref", "--no-deref", "-d", ref, expected)
}

func (c *Client) directRef(ctx context.Context, repo, ref string) error {
	if err := c.checkRef(ctx, repo, ref); err != nil {
		return err
	}
	observed, err := c.command(ctx, "git-read-symref:"+randomKey(), repo, "symbolic-ref", "-q", ref)
	if err != nil {
		return err
	}
	if observed.ExitCode != 1 {
		return domain.ErrConflict
	}
	return nil
}

// RefreshDetached changes only an already clean detached view at the expected
// commit. It never forces checkout, resets, cleans or advances a stable ref.
func (c *Client) RefreshDetached(ctx context.Context, key, path, expected, next string) error {
	if !ValidOID(expected) || !ValidOID(next) {
		return domain.ErrInvalidRequest
	}
	snapshot, err := c.Snapshot(ctx, path)
	if err != nil {
		return err
	}
	if snapshot.OID != expected || snapshot.Branch != "" || snapshot.Dirty || len(snapshot.Ignored) > 0 {
		return domain.ErrConflict
	}
	return c.effect(ctx, key, path, "checkout", "--detach", next)
}

// RemoveOwnedTree is reserved for marker-verified exclusive Run worktrees.
// A single --force permits ignored artifacts but cannot override a lock.
func (c *Client) RemoveOwnedTree(ctx context.Context, key string, w domain.WorktreeSpec, expected string, discard bool) error {
	snap, err := c.Snapshot(ctx, w.Path)
	if err != nil {
		return err
	}
	_, common, err := c.identity(ctx, w.RepoPath)
	if err != nil {
		return err
	}
	if snap.Path != w.Path || snap.CommonDir != common || common != w.CommonDir || snap.Branch != w.Branch || snap.OID != expected || (!discard && snap.Dirty) || !strings.HasPrefix(w.Branch, "refs/heads/codex/") || w.OwnerToken == "" {
		return domain.ErrConflict
	}
	return c.effect(ctx, key, w.RepoPath, "worktree", "remove", "--force", "--", w.Path)
}
