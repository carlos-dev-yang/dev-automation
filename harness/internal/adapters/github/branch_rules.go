package github

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// ReadBranchRules uses the server's matching active-rules endpoint, including
// inherited rules. It does not implement its own wildcard or inheritance logic.
func (c *Client) ReadBranchRules(ctx context.Context, r domain.BranchProtectionRequest) (domain.BranchRulesObservation, error) {
	if !r.Valid() {
		return domain.BranchRulesObservation{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.BranchRulesObservation{}, err
	}
	rows, err := c.branchRules(bounded, r)
	if err != nil {
		return domain.BranchRulesObservation{}, err
	}
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.BranchRulesObservation{}, err
	}
	o := domain.BranchRulesObservation{Repository: r.Repository, Branch: r.Branch, Scope: "active_rulesets", Rules: rows, ObservedAt: time.Now().UnixMilli(), ProviderVersion: apiVersion}
	if !o.Valid() {
		return domain.BranchRulesObservation{}, &domain.PRReadFailure{Code: "invalid_branch_rules"}
	}
	return o, nil
}
func (c *Client) branchRules(ctx context.Context, r domain.BranchProtectionRequest) ([]domain.BranchRule, error) {
	all := []domain.BranchRule{}
	seen := map[string]bool{}
	endpoint := c.repositoryEndpoint(r.Repository) + "/rules/branches/" + url.PathEscape(r.Branch)
	for page := 1; page <= 10; page++ {
		var rows []domain.BranchRule
		if err := c.readJSON(ctx, endpoint+"?per_page=100&page="+strconv.Itoa(page), &rows); err != nil {
			return nil, err
		}
		if rows == nil || len(rows) > 100 {
			return nil, &domain.PRReadFailure{Code: "incomplete_branch_rules"}
		}
		for _, row := range rows {
			if !row.Valid(r.Repository) || seen[row.Identity()] {
				return nil, &domain.PRReadFailure{Code: "invalid_branch_rules"}
			}
			seen[row.Identity()] = true
			all = append(all, row)
		}
		if len(rows) < 100 {
			return all, nil
		}
	}
	// A full final page has no proof of exhaustion. Do not return a truncated set.
	return nil, &domain.PRReadFailure{Code: "branch_rules_limit"}
}
