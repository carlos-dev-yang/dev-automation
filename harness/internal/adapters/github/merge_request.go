package github

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"net/http"
	"strconv"
	"time"
)

// RequestMerge never retries the async write. HTTP acceptance is not evidence
// that checks passed or that a merge happened; the kernel observes the PR.
func (c *Client) RequestMerge(ctx context.Context, r domain.PRMergeRequest) error {
	if !r.Valid() {
		return domain.ErrInvalidRequest
	}
	if c.token == "" {
		return domain.ErrUnauthorized
	}
	bounded, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.PR.Repository); err != nil {
		return err
	}
	payload, err := domain.EncodeStrict(struct {
		SHA    string `json:"sha"`
		Method string `json:"merge_method"`
		Action string `json:"merge_action"`
		Bypass bool   `json:"bypass_rules"`
	}{r.HeadOID, r.Method, "direct_merge", false})
	if err != nil {
		return err
	}
	var response struct {
		Status string `json:"status"`
	}
	endpoint := c.repositoryEndpoint(r.PR.Repository) + "/pulls/" + strconv.FormatInt(r.PR.Number, 10) + "/merge-async"
	return c.requestJSON(bounded, http.MethodPut, endpoint, payload, http.StatusAccepted, &response)
}
