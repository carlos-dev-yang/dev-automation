package github

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type enabledFlag struct {
	Enabled *bool `json:"enabled"`
}
type protectionActors struct {
	Users []checkSource `json:"users"`
	Teams []checkSource `json:"teams"`
	Apps  []checkSource `json:"apps"`
}
type pullRequestProtection struct {
	Count            *int              `json:"required_approving_review_count"`
	DismissStale     *bool             `json:"dismiss_stale_reviews"`
	CodeOwners       *bool             `json:"require_code_owner_reviews"`
	LastPushApproval *bool             `json:"require_last_push_approval"`
	Bypass           *protectionActors `json:"bypass_pull_request_allowances"`
}
type branchProtection struct {
	URL      string                 `json:"url"`
	Admins   *enabledFlag           `json:"enforce_admins"`
	Force    *enabledFlag           `json:"allow_force_pushes"`
	Deletion *enabledFlag           `json:"allow_deletions"`
	Checks   json.RawMessage        `json:"required_status_checks"`
	Reviews  *pullRequestProtection `json:"required_pull_request_reviews"`
}

// ReadBranchProtection reads classic policy facts, not rulesets or the current
// actor's bypass authority. Identity reads bracket the policy GET; this is not
// an atomic snapshot and does not qualify a repository as an enforced baseline.
func (c *Client) ReadBranchProtection(ctx context.Context, r domain.BranchProtectionRequest) (domain.BranchProtectionObservation, error) {
	if !r.Valid() {
		return domain.BranchProtectionObservation{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.BranchProtectionObservation{}, err
	}
	var dto branchProtection
	if err := c.readJSON(bounded, c.repositoryEndpoint(r.Repository)+"/branches/"+url.PathEscape(r.Branch)+"/protection", &dto); err != nil {
		return domain.BranchProtectionObservation{}, err
	}
	if !validProtectionURL(dto.URL, r) {
		return domain.BranchProtectionObservation{}, &domain.PRReadFailure{Code: "policy_identity_mismatch"}
	}
	o := domain.BranchProtectionObservation{Repository: r.Repository, Branch: r.Branch, Scope: "classic", EnforceAdmins: flagValue(dto.Admins), AllowForcePushes: flagValue(dto.Force), AllowDeletions: flagValue(dto.Deletion), Reviews: dto.Reviews.observation(), ObservedAt: time.Now().UnixMilli(), ProviderVersion: apiVersion}
	if len(dto.Checks) > 0 {
		o.ChecksAbsent = bytes.Equal(bytes.TrimSpace(dto.Checks), []byte("null"))
		if err := json.Unmarshal(dto.Checks, &o.Checks); err != nil {
			return domain.BranchProtectionObservation{}, &domain.PRReadFailure{Code: "invalid_policy"}
		}
	}
	if !o.Valid() {
		return domain.BranchProtectionObservation{}, &domain.PRReadFailure{Code: "invalid_policy"}
	}
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.BranchProtectionObservation{}, err
	}
	return o, nil
}
func validProtectionURL(raw string, r domain.BranchProtectionRequest) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "api.github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	prefix := "/repos/" + r.Repository.Owner + "/" + r.Repository.Name
	return len(u.Path) > len(prefix) && strings.EqualFold(u.Path[:len(prefix)], prefix) && u.Path[len(prefix):] == "/branches/"+r.Branch+"/protection"
}
func flagValue(f *enabledFlag) *bool {
	if f == nil {
		return nil
	}
	return f.Enabled
}
func (p *pullRequestProtection) observation() *domain.ProtectedReviews {
	if p == nil {
		return nil
	}
	result := &domain.ProtectedReviews{Count: p.Count, DismissStale: p.DismissStale, CodeOwners: p.CodeOwners, LastPushApproval: p.LastPushApproval}
	if p.Bypass != nil {
		result.Bypass = &domain.ProtectionActors{Users: sourceIDs(p.Bypass.Users), Teams: sourceIDs(p.Bypass.Teams), Apps: sourceIDs(p.Bypass.Apps)}
	}
	return result
}
func sourceIDs(sources []checkSource) []int64 {
	if sources == nil {
		return nil
	}
	ids := make([]int64, len(sources))
	for i, source := range sources {
		ids[i] = source.ID
	}
	return ids
}
