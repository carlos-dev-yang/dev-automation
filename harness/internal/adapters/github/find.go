package github

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// FindPR checks the registered repository identity, enumerates the exact
// head/base pair, and confirms a unique marker through a fresh detail read.
func (c *Client) FindPR(ctx context.Context, r domain.PRLookupRequest) (*domain.PRObservation, error) {
	if !r.Valid() {
		return nil, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return nil, err
	}
	match, err := c.findPRNumber(bounded, r)
	if err != nil || match == nil {
		return nil, err
	}
	var detail pullRequest
	endpoint := c.repositoryEndpoint(r.Repository) + "/pulls/" + strconv.FormatInt(match.Number, 10)
	if err := c.readJSON(bounded, endpoint, &detail); err != nil {
		return nil, err
	}
	if detail.ID != match.ID || !matchesLookup(detail, r) || !hasMarker(detail.Body, r.Marker()) {
		return nil, &domain.PRReadFailure{Code: "lookup_changed"}
	}
	observation, err := detail.observation(domain.PRReadRequest{Repository: r.Repository, Number: match.Number}, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	return &observation, nil
}
func (c *Client) repositoryEndpoint(r domain.PRRepository) string {
	return c.endpoint + "/repos/" + r.Owner + "/" + r.Name
}
func (c *Client) verifyRepository(ctx context.Context, r domain.PRRepository) error {
	var repo repository
	if err := c.readJSON(ctx, c.repositoryEndpoint(r), &repo); err != nil {
		return err
	}
	if !repositoryMatches(&repo, r) {
		return &domain.PRReadFailure{Code: "identity_mismatch"}
	}
	return nil
}
func repositoryMatches(repo *repository, r domain.PRRepository) bool {
	return repo != nil && strconv.FormatInt(repo.ID, 10) == r.ID && strings.EqualFold(repo.FullName, r.Owner+"/"+r.Name)
}
func (c *Client) findPRNumber(ctx context.Context, r domain.PRLookupRequest) (*pullRequest, error) {
	seenIDs := map[int64]bool{}
	seenNumbers := map[int64]bool{}
	var match *pullRequest
	for page := 1; page <= 10; page++ {
		query := url.Values{"head": {r.Repository.Owner + ":" + r.HeadRef()}, "base": {r.BaseRef}, "state": {"all"}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
		var found []pullRequest
		if err := c.readJSON(ctx, c.repositoryEndpoint(r.Repository)+"/pulls?"+query.Encode(), &found); err != nil {
			return nil, err
		}
		if found == nil || len(found) > 100 {
			return nil, &domain.PRReadFailure{Code: "invalid_response"}
		}
		for _, p := range found {
			if !matchesLookup(p, r) || seenIDs[p.ID] || seenNumbers[p.Number] {
				return nil, &domain.PRReadFailure{Code: "invalid_response"}
			}
			seenIDs[p.ID] = true
			seenNumbers[p.Number] = true
			if hasMarker(p.Body, r.Marker()) {
				if match != nil {
					return nil, domain.ErrConflict
				}
				copy := p
				match = &copy
			}
		}
		if len(found) < 100 {
			if match == nil && len(seenIDs) > 0 {
				return nil, domain.ErrConflict
			}
			return match, nil
		}
	}
	return nil, &domain.PRReadFailure{Code: "lookup_limit"}
}
func matchesLookup(p pullRequest, r domain.PRLookupRequest) bool {
	if p.ID <= 0 || p.Number <= 0 || !validBranch(p.Head) || !validBranch(p.Base) || p.Head.Ref != r.HeadRef() || p.Base.Ref != r.BaseRef || !repositoryMatches(p.Base.Repo, r.Repository) {
		return false
	}
	return p.Head.Repo == nil || strconv.FormatInt(p.Head.Repo.ID, 10) == r.Repository.ID
}
func hasMarker(body *string, marker string) bool {
	if body == nil {
		return false
	}
	for _, line := range strings.Split(*body, "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}
	return false
}
