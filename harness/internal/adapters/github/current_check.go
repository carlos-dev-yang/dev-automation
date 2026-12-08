package github

import (
	"context"
	"reflect"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// ReadCurrentCheck combines the provider's latest selector with all scoped
// executions, so a completed historical success cannot hide an active rerun.
// Reads are bounded and compared, but are not an atomic provider snapshot.
func (c *Client) ReadCurrentCheck(ctx context.Context, r domain.CurrentCheckRequest) (*domain.RemoteCheckObservation, error) {
	if !r.Valid() {
		return nil, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return nil, err
	}
	count, err := c.checkSuiteCount(bounded, r)
	if err != nil {
		return nil, err
	}
	all, err := c.scopedChecks(bounded, r, "all")
	if err != nil {
		return nil, err
	}
	selected, err := c.scopedChecks(bounded, r, "latest")
	if err != nil {
		return nil, err
	}
	if !currentSelectionCompatible(all, selected) {
		return nil, &domain.PRReadFailure{Code: "selection_ambiguous"}
	}
	var observation *domain.RemoteCheckObservation
	for id, check := range selected { // latest is empty or exactly one.
		o, err := c.ReadCheck(bounded, domain.RemoteCheckRequest{Repository: r.Repository, ID: id})
		if err != nil {
			return nil, err
		}
		if !selectedCheckMatches(check, o) {
			return nil, &domain.PRReadFailure{Code: "selection_changed"}
		}
		if o.AppSlug == "" {
			return nil, &domain.PRReadFailure{Code: "check_source_unavailable"}
		}
		if o.AppSlug == "github-actions" {
			o.Workflow, err = c.readActionsOrigin(bounded, o)
			if err != nil {
				return nil, err
			}
		}
		observation = &o
	}
	if err := c.recheckSelection(bounded, r, all, selected, count); err != nil {
		return nil, err
	}
	return observation, nil
}

func (c *Client) recheckSelection(ctx context.Context, r domain.CurrentCheckRequest, all, selected map[int64]checkRun, count int) error {
	after, err := c.scopedChecks(ctx, r, "all")
	if err != nil {
		return err
	}
	latest, err := c.scopedChecks(ctx, r, "latest")
	if err != nil {
		return err
	}
	afterCount, err := c.checkSuiteCount(ctx, r)
	if err != nil {
		return err
	}
	if count != afterCount || !reflect.DeepEqual(all, after) || !reflect.DeepEqual(selected, latest) {
		return &domain.PRReadFailure{Code: "selection_changed"}
	}
	return c.verifyRepository(ctx, r.Repository)
}

func currentSelectionCompatible(all, selected map[int64]checkRun) bool {
	if len(selected) == 0 {
		return len(all) == 0
	}
	if len(selected) != 1 {
		return false
	}
	for id, check := range all {
		if current, ok := selected[id]; ok {
			if !reflect.DeepEqual(current, check) {
				return false
			}
		} else if check.Status != "completed" {
			return false
		}
	}
	for id := range selected {
		if _, ok := all[id]; !ok {
			return false
		}
	}
	return true
}

func selectedCheckMatches(c checkRun, o domain.RemoteCheckObservation) bool {
	if !o.Valid() || c.ID != o.ID || c.Suite == nil || c.Suite.ID != o.SuiteID || c.App == nil || c.App.ID != o.AppID || c.App.Slug != o.AppSlug || c.Name != o.Name || c.HeadSHA != o.HeadOID || c.ExternalID != o.ExternalID || c.Status != o.Status {
		return false
	}
	conclusion, completed := "", int64(0)
	if c.Conclusion != nil {
		conclusion = *c.Conclusion
	}
	if c.CompletedAt != nil {
		completed = c.CompletedAt.UnixMilli()
	}
	return conclusion == o.Conclusion && completed == o.CompletedAt
}
