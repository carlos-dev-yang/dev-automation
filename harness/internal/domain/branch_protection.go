package domain

import (
	"strings"
	"unicode/utf8"
)

type BranchProtectionRequest struct {
	Repository PRRepository `json:"repository"`
	Branch     string       `json:"branch"`
}

func (r BranchProtectionRequest) Valid() bool {
	return r.Repository.Valid() && validPRBranchName(r.Branch)
}

type RequiredAppCheck struct {
	Context string `json:"context"`
	AppID   *int64 `json:"app_id"`
}
type ProtectedChecks struct {
	Strict   *bool              `json:"strict"`
	Contexts []string           `json:"contexts"`
	Checks   []RequiredAppCheck `json:"checks"`
}
type ProtectionActors struct {
	Users []int64 `json:"users"`
	Teams []int64 `json:"teams"`
	Apps  []int64 `json:"apps"`
}
type ProtectedReviews struct {
	Count            *int              `json:"required_approving_review_count"`
	DismissStale     *bool             `json:"dismiss_stale_reviews"`
	CodeOwners       *bool             `json:"require_code_owner_reviews"`
	LastPushApproval *bool             `json:"require_last_push_approval"`
	Bypass           *ProtectionActors `json:"bypass_pull_request_allowances"`
}

// BranchProtectionObservation describes classic protection only. Nil fields
// mean unobserved facts, never a default prohibition or complete policy proof.
type BranchProtectionObservation struct {
	Repository       PRRepository      `json:"repository"`
	Branch           string            `json:"branch"`
	Scope            string            `json:"scope"`
	EnforceAdmins    *bool             `json:"enforce_admins"`
	AllowForcePushes *bool             `json:"allow_force_pushes"`
	AllowDeletions   *bool             `json:"allow_deletions"`
	Checks           *ProtectedChecks  `json:"required_status_checks"`
	ChecksAbsent     bool              `json:"required_status_checks_absent,omitempty"`
	Reviews          *ProtectedReviews `json:"required_pull_request_reviews"`
	ObservedAt       int64             `json:"observed_at"`
	ProviderVersion  string            `json:"provider_version"`
}

func (o BranchProtectionObservation) Valid() bool {
	if !(BranchProtectionRequest{Repository: o.Repository, Branch: o.Branch}).Valid() || o.Scope != "classic" || o.ObservedAt <= 0 || o.ProviderVersion == "" {
		return false
	}
	return (!o.ChecksAbsent || o.Checks == nil) && o.Checks.valid() && o.Reviews.valid()
}
func (c *ProtectedChecks) valid() bool {
	if c == nil {
		return true
	}
	if len(c.Contexts) > 1000 || len(c.Checks) > 1000 {
		return false
	}
	contexts := map[string]bool{}
	for _, name := range c.Contexts {
		if !validCheckContext(name) || contexts[name] {
			return false
		}
		contexts[name] = true
	}
	checks := map[string]bool{}
	for _, check := range c.Checks {
		if !validCheckContext(check.Context) || checks[check.Context] || check.AppID != nil && *check.AppID != -1 && *check.AppID <= 0 {
			return false
		}
		checks[check.Context] = true
	}
	return true
}
func validCheckContext(name string) bool {
	return strings.TrimSpace(name) != "" && len(name) <= 256 && utf8.ValidString(name) && !strings.ContainsAny(name, "\x00\r\n")
}
func (r *ProtectedReviews) valid() bool {
	if r == nil {
		return true
	}
	if r.Count != nil && (*r.Count < 0 || *r.Count > 6) {
		return false
	}
	if r.Bypass == nil {
		return true
	}
	for _, ids := range [][]int64{r.Bypass.Users, r.Bypass.Teams, r.Bypass.Apps} {
		if len(ids) > 1000 {
			return false
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return true
}
