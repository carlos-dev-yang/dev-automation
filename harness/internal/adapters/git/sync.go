package git

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// PushCommit is the transport primitive. The kernel must bind the registered
// endpoint/ref to an authorized Run, exact verdict and durable effect first.
// It never retries, resolves HEAD, fetches, merges, or forces an update.
func (c *Client) PushCommit(ctx context.Context, key, repo, endpoint, ref, oid string) (domain.RemoteRefObservation, error) {
	args, err := c.pushPreflight(ctx, key, repo, endpoint, ref, oid)
	if err != nil {
		return domain.RemoteRefObservation{}, &domain.SyncNotSent{Cause: err}
	}
	out, err := c.command(ctx, key, repo, args...)
	if err != nil {
		return domain.RemoteRefObservation{}, err
	}
	if err := parsePush(out.Stdout, out.ExitCode, oid+":"+ref); err != nil {
		return domain.RemoteRefObservation{}, err
	}
	observed, err := c.ObserveRemoteRef(ctx, repo, endpoint, ref)
	if err != nil {
		return domain.RemoteRefObservation{}, err
	}
	if !observed.Exists || observed.OID != oid {
		return observed, domain.ErrConflict
	}
	return observed, nil
}

func (c *Client) pushPreflight(ctx context.Context, key, repo, endpoint, ref, oid string) ([]string, error) {
	if key == "" || !ValidOID(oid) {
		return nil, domain.ErrInvalidRequest
	}
	args, err := c.remotePreflight(ctx, repo, endpoint, ref)
	if err != nil {
		return nil, err
	}
	actual, err := c.ResolveCommit(ctx, repo, oid)
	if err != nil {
		return nil, err
	}
	if actual != oid {
		return nil, domain.ErrConflict
	}
	return append(args, "push", "--porcelain", "--no-force", "--no-mirror", "--no-follow-tags", "--no-signed", "--recurse-submodules=no", "--", endpoint, oid+":"+ref), nil
}

func (c *Client) remotePreflight(ctx context.Context, repo, endpoint, ref string) ([]string, error) {
	args, err := remoteArguments(endpoint)
	if err != nil {
		return nil, err
	}
	if err := c.checkRef(ctx, repo, ref); err != nil {
		return nil, err
	}
	// A URL rewrite can make push and ls-remote observe different repositories.
	// Provider push options also carry unapproved server-side actions. These
	// features require a separate capability rather than ambient configuration.
	out, err := c.command(ctx, "git-read-remote-config:"+randomKey(), repo, "config", "--get-regexp", `^(url\..*\.(insteadof|pushinsteadof)|push\.pushoption)$`)
	if err != nil {
		return nil, err
	}
	if out.ExitCode == 0 {
		return nil, domain.ErrConflict
	}
	if out.ExitCode != 1 || len(out.Stdout) != 0 {
		return nil, domain.ErrEvidenceUnavailable
	}
	return args, nil
}

func remoteArguments(endpoint string) ([]string, error) {
	if endpoint == "" || strings.ContainsAny(endpoint, "\x00\r\n\t") {
		return nil, domain.ErrInvalidRequest
	}
	args := []string{"-c", "protocol.allow=never"}
	if filepath.IsAbs(endpoint) {
		return append(args, "-c", "protocol.file.allow=always"), nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return nil, domain.ErrInvalidRequest
	}
	// Only a credential-free registered endpoint, never a remote alias/helper.
	// SSH, URL rewrites and provider credentials are separate capabilities.
	return append(args, "-c", "protocol.https.allow=always", "-c", "http."+endpoint+".followRedirects=false"), nil
}

// ObserveRemoteRef does not fetch objects or update local/remote refs.
func (c *Client) ObserveRemoteRef(ctx context.Context, repo, endpoint, ref string) (domain.RemoteRefObservation, error) {
	args, err := c.remotePreflight(ctx, repo, endpoint, ref)
	if err != nil {
		return domain.RemoteRefObservation{}, err
	}
	args = append(args, "ls-remote", "--quiet", "--exit-code", "--refs", "--", endpoint, ref)
	out, err := c.command(ctx, "git-read-remote:"+randomKey(), repo, args...)
	if err != nil {
		return domain.RemoteRefObservation{}, err
	}
	return parseRemoteRef(out.Stdout, out.ExitCode, ref)
}

func parseRemoteRef(data []byte, exit int, ref string) (domain.RemoteRefObservation, error) {
	if exit == 2 && len(data) == 0 {
		return domain.RemoteRefObservation{}, nil
	}
	if exit != 0 {
		return domain.RemoteRefObservation{}, domain.ErrEvidenceUnavailable
	}
	line := strings.TrimSuffix(string(data), "\n")
	oid, gotRef, ok := strings.Cut(line, "\t")
	if !ok || !ValidOID(oid) || gotRef != ref {
		return domain.RemoteRefObservation{}, domain.ErrEvidenceUnavailable
	}
	return domain.RemoteRefObservation{Exists: true, OID: oid}, nil
}

func parsePush(data []byte, exit int, refspec string) error {
	count, flag := 0, ""
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, "\t") {
			continue // human-readable transport header/footer, never proof
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 || parts[1] != refspec {
			return domain.ErrEvidenceUnavailable
		}
		count++
		flag = parts[0]
	}
	if count != 1 {
		return domain.ErrEvidenceUnavailable
	}
	if flag == "!" && exit != 0 {
		return domain.ErrConflict
	}
	if exit != 0 || (flag != " " && flag != "*" && flag != "=") {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
