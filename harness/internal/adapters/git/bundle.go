package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// ExportBundle exports exactly one named result ref with its complete history.
// It never changes repository refs or silently falls back to all refs.
func (c *Client) ExportBundle(ctx context.Context, key, repo, ref, expected, path string) error {
	if !ValidOID(expected) || !filepath.IsAbs(path) {
		return domain.ErrInvalidRequest
	}
	if err := c.directRef(ctx, repo, ref); err != nil {
		return err
	}
	current, err := c.ResolveCommit(ctx, repo, ref)
	if err != nil {
		return err
	}
	if current != expected {
		return domain.ErrConflict
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return domain.ErrConflict
	}
	if err := c.effect(ctx, key, repo, "bundle", "create", path, ref); err != nil {
		return err
	}
	return c.bundleHead(ctx, repo, path, ref, expected)
}
func (c *Client) bundleHead(ctx context.Context, repo, path, ref, expected string) error {
	heads, err := c.read(ctx, repo, "bundle", "list-heads", path)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(heads)) != expected+" "+ref {
		return domain.ErrConflict
	}
	return nil
}

// VerifyBundleRestore reconstructs an independent bare repository. Verifying
// only in the source repo would hide missing prerequisite objects in thin packs.
// The caller owns this scratch path and its later cleanup.
func (c *Client) VerifyBundleRestore(ctx context.Context, key, path, ref, expected string, objects []string, restore string) error {
	if !filepath.IsAbs(path) || !filepath.IsAbs(restore) || !ValidOID(expected) || !validRef(ref) || len(objects) == 0 || len(objects) > 128 {
		return domain.ErrInvalidRequest
	}
	for _, oid := range objects {
		if !ValidOID(oid) {
			return domain.ErrInvalidRequest
		}
	}
	if _, err := os.Lstat(restore); !os.IsNotExist(err) {
		return domain.ErrConflict
	}
	if err := os.Mkdir(restore, 0700); err != nil {
		return err
	}
	format := "sha1"
	if len(expected) == 64 {
		format = "sha256"
	}
	if err := c.effect(ctx, key+":init", restore, "init", "--bare", "--object-format="+format, "."); err != nil {
		return err
	}
	if err := c.bundleHead(ctx, restore, path, ref, expected); err != nil {
		return err
	}
	if err := c.effect(ctx, key+":verify", restore, "bundle", "verify", path); err != nil {
		return err
	}
	if err := c.effect(ctx, key+":fetch", restore, "fetch", "--no-tags", "--no-write-fetch-head", "--", path, ref+":refs/heads/restored"); err != nil {
		return err
	}
	actual, err := c.ResolveCommit(ctx, restore, "refs/heads/restored")
	if err != nil {
		return err
	}
	if actual != expected {
		return domain.ErrConflict
	}
	for _, oid := range objects {
		if _, err := c.read(ctx, restore, "cat-file", "-e", oid+"^{commit}"); err != nil {
			return err
		}
	}
	return nil
}

// ConfirmRestoreExit requires the final exclusive restore command to have
// quiesced. This says nothing about the bundle's validity or its exit code.
func (c *Client) ConfirmRestoreExit(ctx context.Context, key string) error {
	observer, ok := c.runner.(interface {
		ConfirmCommandExit(context.Context, string) error
	})
	if !ok {
		return domain.ErrUnsupported
	}
	return observer.ConfirmCommandExit(ctx, key+":fetch")
}
