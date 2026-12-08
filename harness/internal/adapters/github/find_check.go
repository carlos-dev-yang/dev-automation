package github

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type checkPage struct {
	Total  *int       `json:"total_count"`
	Checks []checkRun `json:"check_runs"`
}
type suiteCountPage struct {
	Total  *int         `json:"total_count"`
	Suites []checkSuite `json:"check_suites"`
}

// FindCheck reconciles a fixed publish identity through reads only. Absence is
// never permission to publish again. The reference API's 1000-suite limit is
// checked without App/name filters before and after bounded pagination.
func (c *Client) FindCheck(ctx context.Context, r domain.RemoteCheckLookupRequest) (*domain.RemoteCheckObservation, error) {
	if !r.Valid() {
		return nil, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return nil, err
	}
	scope := domain.CurrentCheckRequest{Repository: r.Repository, HeadOID: r.HeadOID, Check: domain.TrustedCheck{Name: r.Name, AppID: r.AppID}}
	before, err := c.checkSuiteCount(bounded, scope)
	if err != nil {
		return nil, err
	}
	id, err := c.findCheckID(bounded, r)
	if err != nil {
		return nil, err
	}
	after, err := c.checkSuiteCount(bounded, scope)
	if err != nil {
		return nil, err
	}
	if before != after {
		return nil, &domain.PRReadFailure{Code: "lookup_changed"}
	}
	if id == 0 {
		return nil, nil
	}
	o, err := c.ReadCheck(bounded, domain.RemoteCheckRequest{Repository: r.Repository, ID: id})
	if err != nil {
		return nil, err
	}
	if o.HeadOID != r.HeadOID || o.AppID != r.AppID || o.Name != r.Name || o.ExternalID != r.ExternalID {
		return nil, &domain.PRReadFailure{Code: "lookup_changed"}
	}
	return &o, nil
}
func (c *Client) checkSuiteCount(ctx context.Context, r domain.CurrentCheckRequest) (int, error) {
	var page suiteCountPage
	endpoint := c.repositoryEndpoint(r.Repository) + "/commits/" + r.HeadOID + "/check-suites?per_page=1&page=1"
	if err := c.readJSON(ctx, endpoint, &page); err != nil {
		return 0, err
	}
	if page.Total == nil || *page.Total < 0 || page.Suites == nil || len(page.Suites) != min(*page.Total, 1) {
		return 0, &domain.PRReadFailure{Code: "invalid_response"}
	}
	if *page.Total > 1000 {
		return 0, &domain.PRReadFailure{Code: "lookup_limit"}
	}
	for _, suite := range page.Suites {
		if suite.ID <= 0 || suite.HeadSHA != r.HeadOID || !repositoryMatches(suite.Repository, r.Repository) {
			return 0, &domain.PRReadFailure{Code: "check_identity_mismatch"}
		}
	}
	return *page.Total, nil
}
func (c *Client) findCheckID(ctx context.Context, r domain.RemoteCheckLookupRequest) (int64, error) {
	scope := domain.CurrentCheckRequest{Repository: r.Repository, HeadOID: r.HeadOID, Check: domain.TrustedCheck{Name: r.Name, AppID: r.AppID}}
	checks, err := c.scopedChecks(ctx, scope, "all")
	if err != nil {
		return 0, err
	}
	var match int64
	for id, check := range checks {
		if check.ExternalID == r.ExternalID {
			if match != 0 {
				return 0, domain.ErrConflict
			}
			match = id
		}
	}
	return match, nil
}

// scopedChecks reads a complete bounded scope, without filtering away active
// executions. latest is intentionally rejected when the provider selects more
// than one execution; the client never invents ordering from numeric IDs.
func (c *Client) scopedChecks(ctx context.Context, r domain.CurrentCheckRequest, filter string) (map[int64]checkRun, error) {
	seen := map[int64]checkRun{}
	total := -1
	for page := 1; page <= 10; page++ {
		q := url.Values{"app_id": {strconv.FormatInt(r.Check.AppID, 10)}, "check_name": {r.Check.Name}, "filter": {filter}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
		var dto checkPage
		if err := c.readJSON(ctx, c.repositoryEndpoint(r.Repository)+"/commits/"+r.HeadOID+"/check-runs?"+q.Encode(), &dto); err != nil {
			return nil, err
		}
		if dto.Total == nil || *dto.Total < 0 || dto.Checks == nil || len(dto.Checks) > 100 {
			return nil, &domain.PRReadFailure{Code: "invalid_response"}
		}
		if *dto.Total > 1000 {
			return nil, &domain.PRReadFailure{Code: "lookup_limit"}
		}
		if filter == "latest" && *dto.Total > 1 {
			return nil, &domain.PRReadFailure{Code: "selection_ambiguous"}
		}
		if total >= 0 && total != *dto.Total {
			return nil, &domain.PRReadFailure{Code: "lookup_changed"}
		}
		total = *dto.Total
		for _, check := range dto.Checks {
			_, duplicate := seen[check.ID]
			if !checkScopeMatches(check, r) || duplicate {
				return nil, &domain.PRReadFailure{Code: "invalid_response"}
			}
			seen[check.ID] = check
		}
		if len(seen) > total {
			return nil, &domain.PRReadFailure{Code: "invalid_response"}
		}
		if len(seen) == total {
			return seen, nil
		}
		if len(dto.Checks) < 100 {
			return nil, &domain.PRReadFailure{Code: "incomplete_lookup"}
		}
	}
	return nil, &domain.PRReadFailure{Code: "lookup_limit"}
}
func checkScopeMatches(c checkRun, r domain.CurrentCheckRequest) bool {
	return c.ID > 0 && c.App != nil && c.App.ID == r.Check.AppID && c.Suite != nil && c.Suite.ID > 0 && c.HeadSHA == r.HeadOID && c.Name == r.Check.Name
}
