package github

import (
	"context"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type checkSource struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
}
type checkRun struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	HeadSHA     string       `json:"head_sha"`
	ExternalID  string       `json:"external_id"`
	Status      string       `json:"status"`
	Conclusion  *string      `json:"conclusion"`
	CompletedAt *time.Time   `json:"completed_at"`
	App         *checkSource `json:"app"`
	Suite       *checkSource `json:"check_suite"`
}
type checkSuite struct {
	ID         int64        `json:"id"`
	HeadSHA    string       `json:"head_sha"`
	Status     string       `json:"status"`
	Conclusion *string      `json:"conclusion"`
	UpdatedAt  *time.Time   `json:"updated_at"`
	App        *checkSource `json:"app"`
	Repository *repository  `json:"repository"`
}

// ReadCheck binds an individual check to its suite's repository, commit and App.
// A re-request may leave the check successful while its suite is queued; both
// observations are preserved. These two GETs are not an atomic server snapshot.
func (c *Client) ReadCheck(ctx context.Context, r domain.RemoteCheckRequest) (domain.RemoteCheckObservation, error) {
	if !r.Valid() {
		return domain.RemoteCheckObservation{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var check checkRun
	if err := c.readJSON(bounded, c.repositoryEndpoint(r.Repository)+"/check-runs/"+strconv.FormatInt(r.ID, 10), &check); err != nil {
		return domain.RemoteCheckObservation{}, err
	}
	return c.readCheckObservation(bounded, r, check)
}
func (c *Client) readCheckObservation(ctx context.Context, r domain.RemoteCheckRequest, check checkRun) (domain.RemoteCheckObservation, error) {
	if !r.Valid() {
		return domain.RemoteCheckObservation{}, domain.ErrInvalidRequest
	}
	if check.ID != r.ID || check.Suite == nil || check.Suite.ID <= 0 || check.App == nil || check.App.ID <= 0 {
		return domain.RemoteCheckObservation{}, &domain.PRReadFailure{Code: "invalid_check"}
	}
	var suite checkSuite
	if err := c.readJSON(ctx, c.repositoryEndpoint(r.Repository)+"/check-suites/"+strconv.FormatInt(check.Suite.ID, 10), &suite); err != nil {
		return domain.RemoteCheckObservation{}, err
	}
	if suite.ID != check.Suite.ID || suite.HeadSHA != check.HeadSHA || suite.App == nil || suite.App.ID != check.App.ID || !repositoryMatches(suite.Repository, r.Repository) {
		return domain.RemoteCheckObservation{}, &domain.PRReadFailure{Code: "check_identity_mismatch"}
	}
	o := domain.RemoteCheckObservation{Repository: r.Repository, ID: check.ID, SuiteID: suite.ID, AppID: check.App.ID, Name: check.Name, HeadOID: check.HeadSHA, ExternalID: check.ExternalID, Status: check.Status, SuiteStatus: suite.Status, ObservedAt: time.Now().UnixMilli(), ProviderVersion: apiVersion}
	if check.App.Slug != "" && suite.App.Slug != "" {
		if check.App.Slug != suite.App.Slug {
			return domain.RemoteCheckObservation{}, &domain.PRReadFailure{Code: "check_identity_mismatch"}
		}
		o.AppSlug = check.App.Slug
	}
	if check.Conclusion != nil {
		o.Conclusion = *check.Conclusion
	}
	if suite.Conclusion != nil {
		o.SuiteConclusion = *suite.Conclusion
	}
	if check.CompletedAt != nil {
		o.CompletedAt = check.CompletedAt.UnixMilli()
	}
	if suite.UpdatedAt != nil {
		o.SuiteUpdatedAt = suite.UpdatedAt.UnixMilli()
	}
	if !o.Valid() {
		return domain.RemoteCheckObservation{}, &domain.PRReadFailure{Code: "invalid_check"}
	}
	return o, nil
}
