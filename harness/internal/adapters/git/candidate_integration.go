package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// InspectCandidateIntegration does no fetch, checkout, merge or ref update.
// Missing objects and a base absent from the candidate require new integration
// work; they cannot reuse the candidate's final verification as integration proof.
func (c *Client) InspectCandidateIntegration(ctx context.Context, r domain.CandidateIntegrationRequest) (domain.CandidateIntegrationObservation, error) {
	var empty domain.CandidateIntegrationObservation
	if !r.Valid() {
		return empty, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.candidateProject(bounded, r.Project); err != nil {
		return empty, err
	}
	for _, oid := range []string{r.HeadOID, r.BaseOID} {
		actual, err := c.fixedCommit(bounded, r.Project.RepoPath, oid)
		if err != nil {
			return empty, err
		}
		if actual != oid {
			return empty, domain.ErrConflict
		}
	}
	ancestry, err := c.command(bounded, "git-read-integration:"+randomKey(), r.Project.RepoPath, "--no-replace-objects", "merge-base", "--is-ancestor", r.BaseOID, r.HeadOID)
	if err != nil {
		return empty, err
	}
	if ancestry.ExitCode == 1 {
		return empty, domain.ErrConflict
	}
	if ancestry.ExitCode != 0 {
		return empty, domain.ErrEvidenceUnavailable
	}
	raw, err := c.read(bounded, r.Project.RepoPath, "--no-replace-objects", "rev-parse", "--verify", "--end-of-options", r.HeadOID+"^{tree}")
	if err != nil {
		return empty, err
	}
	result := domain.CandidateIntegrationObservation{ProjectID: r.Project.ID, RepoID: r.Project.RepoID, HeadOID: r.HeadOID, BaseOID: r.BaseOID, TargetOID: r.HeadOID, TreeOID: strings.TrimSpace(string(raw)), Relation: "head_contains_base", ObservedAt: time.Now().UnixMilli()}
	if !result.Valid() {
		return empty, domain.ErrEvidenceUnavailable
	}
	if err := c.candidateProject(bounded, r.Project); err != nil {
		return empty, err
	}
	return result, nil
}
func (c *Client) candidateProject(ctx context.Context, p domain.Project) error {
	root, common, err := c.identity(ctx, p.RepoPath)
	if err != nil {
		return err
	}
	if root != p.RepoPath || common != p.CommonDir {
		return domain.ErrConflict
	}
	if _, err := os.Lstat(filepath.Join(common, "info", "grafts")); err == nil {
		return domain.ErrUnsupported
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (c *Client) fixedCommit(ctx context.Context, repo, oid string) (string, error) {
	raw, err := c.read(ctx, repo, "--no-replace-objects", "rev-parse", "--verify", "--end-of-options", oid+"^{commit}")
	if err != nil {
		return "", err
	}
	actual := strings.TrimSpace(string(raw))
	if !ValidOID(actual) {
		return "", domain.ErrEvidenceUnavailable
	}
	return actual, nil
}
