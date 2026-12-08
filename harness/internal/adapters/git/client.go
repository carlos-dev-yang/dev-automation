// Package git provides bounded Git observations and explicit effects. Authorization,
// resource ownership, preservation and retry decisions belong to the kernel.
package git

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type Runner interface {
	Run(context.Context, process.Spec) (process.Output, error)
}

type commandReconciler interface {
	ReconcileCommand(context.Context, string) error
}
type Client struct {
	executable string
	runner     Runner
}

func New(executable string, runner Runner) (*Client, error) {
	if !filepath.IsAbs(executable) || runner == nil {
		return nil, domain.ErrInvalidRequest
	}
	return &Client{executable: executable, runner: runner}, nil
}
func (c *Client) command(ctx context.Context, key, repo string, args ...string) (process.Output, error) {
	if key == "" || !filepath.IsAbs(repo) {
		return process.Output{}, domain.ErrInvalidRequest
	}
	// Ignore ambient Git redirection/credentials and global hooks. Registered repository
	// configuration remains a trusted input; this is not a sandbox for hostile repositories.
	argv := append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.quotePath=false"}, args...)
	output, err := c.runner.Run(ctx, process.Spec{OperationKey: key, Executable: c.executable, Args: argv, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0"}, Timeout: 30 * time.Second, MaxOutputBytes: 4 << 20})
	if err != nil {
		return output, err
	}
	if !output.ExitKnown || output.Truncated || output.TimedOut {
		return output, domain.ErrEvidenceUnavailable
	}
	return output, nil
}
func (c *Client) read(ctx context.Context, repo string, args ...string) ([]byte, error) {
	output, err := c.command(ctx, "git-read:"+rand.Text(), repo, args...)
	if err != nil {
		return nil, err
	}
	if output.ExitCode != 0 {
		return nil, domain.ErrConflict
	}
	return output.Stdout, nil
}
func (c *Client) effect(ctx context.Context, key, repo string, args ...string) error {
	output, err := c.command(ctx, key, repo, args...)
	if err != nil {
		return err
	}
	if output.ExitCode != 0 {
		return domain.ErrConflict
	}
	return nil
}
func ValidOID(oid string) bool {
	b, err := hex.DecodeString(oid)
	return err == nil && (len(b) == 20 || len(b) == 32) && hex.EncodeToString(b) == oid
}
func validRef(ref string) bool {
	return strings.HasPrefix(ref, "refs/heads/") && !strings.ContainsAny(ref, "\x00\r\n")
}
func (c *Client) checkRef(ctx context.Context, repo, ref string) error {
	if !validRef(ref) {
		return domain.ErrInvalidRequest
	}
	_, err := c.read(ctx, repo, "check-ref-format", ref)
	return err
}
func (c *Client) ResolveCommit(ctx context.Context, repo, ref string) (string, error) {
	if !ValidOID(ref) && ref != "HEAD" && !validRef(ref) && !strings.HasPrefix(ref, "refs/remotes/") {
		return "", domain.ErrInvalidRequest
	}
	data, err := c.read(ctx, repo, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	oid := strings.TrimSpace(string(data))
	if !ValidOID(oid) {
		return "", domain.ErrEvidenceUnavailable
	}
	return oid, nil
}
func canonical(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", domain.ErrInvalidRequest
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}
func (c *Client) identity(ctx context.Context, repo string) (string, string, error) {
	supplied, err := canonical(repo)
	if err != nil {
		return "", "", err
	}
	top, err := c.read(ctx, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	path, err := canonical(strings.TrimSpace(string(top)))
	if err != nil {
		return "", "", err
	}
	if path != supplied {
		return "", "", domain.ErrConflict
	}
	common, err := c.read(ctx, repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	commonPath, err := canonical(strings.TrimSpace(string(common)))
	return path, commonPath, err
}
func zeroOID(oid string) string { return strings.Repeat("0", len(oid)) }

// ResolveReference requires a named branch/tracking ref, not a revision expression.
func (c *Client) ResolveReference(ctx context.Context, repo, ref string) (string, error) {
	if !validRef(ref) && !strings.HasPrefix(ref, "refs/remotes/") {
		return "", domain.ErrInvalidRequest
	}
	if _, err := c.read(ctx, repo, "check-ref-format", ref); err != nil {
		return "", err
	}
	return c.ResolveCommit(ctx, repo, ref)
}
