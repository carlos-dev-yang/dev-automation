package github

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"net/http"
	"time"
)

type createPayload struct {
	Title               string `json:"title"`
	Body                string `json:"body"`
	Head                string `json:"head"`
	Base                string `json:"base"`
	Draft               bool   `json:"draft"`
	MaintainerCanModify bool   `json:"maintainer_can_modify"`
}

// CreateDraft never retries POST. Existing marker matches are returned as reads;
// the kernel must distinguish correlation from its own publication authority.
func (c *Client) CreateDraft(ctx context.Context, r domain.PRDraftRequest) (domain.PRCreateResult, error) {
	var result domain.PRCreateResult
	if !r.Valid() {
		return result, &domain.PRCreateNotSent{Cause: domain.ErrInvalidRequest}
	}
	if c.token == "" {
		return result, &domain.PRCreateNotSent{Cause: domain.ErrUnauthorized}
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	existing, err := c.FindPR(bounded, r.Lookup)
	if err != nil {
		return result, &domain.PRCreateNotSent{Cause: err}
	}
	if existing != nil {
		if !draftCandidateMatches(*existing, r) {
			return result, &domain.PRCreateNotSent{Cause: domain.ErrConflict}
		}
		return domain.PRCreateResult{Observation: *existing, AlreadyExists: true}, nil
	}
	if err := c.verifyDraftHead(bounded, r); err != nil {
		return result, &domain.PRCreateNotSent{Cause: err}
	}
	payload, err := domain.EncodeStrict(createPayload{Title: r.Title, Body: r.BodyWithMarker(), Head: r.Lookup.HeadRef(), Base: r.Lookup.BaseRef, Draft: true, MaintainerCanModify: false})
	if err != nil {
		return result, &domain.PRCreateNotSent{Cause: err}
	}
	var response pullRequest
	// There is no server-side expected-head CAS on PR creation. Preserve actual
	// post-dispatch drift for reconciliation instead of reporting approval/PASS.
	err = c.requestJSON(bounded, http.MethodPost, c.repositoryEndpoint(r.Lookup.Repository)+"/pulls", payload, http.StatusCreated, &response)
	if err != nil {
		return result, err
	}
	observed, err := response.observation(domain.PRReadRequest{Repository: r.Lookup.Repository, Number: response.Number}, time.Now().UnixMilli())
	if err != nil {
		return result, err
	}
	result.Observation = observed
	if !draftCandidateMatches(observed, r) || !hasMarker(response.Body, r.Lookup.Marker()) || !observed.Draft || observed.State != domain.PROpen {
		return result, domain.ErrConflict
	}
	return result, nil
}
func draftCandidateMatches(o domain.PRObservation, r domain.PRDraftRequest) bool {
	return o.HeadOID == r.HeadOID && o.HeadRepositoryID == r.Lookup.Repository.ID && o.HeadRef == r.Lookup.HeadRef() && o.BaseRef == r.Lookup.BaseRef
}
func (c *Client) verifyDraftHead(ctx context.Context, r domain.PRDraftRequest) error {
	var observed struct {
		Ref    string `json:"ref"`
		Object struct {
			Type string `json:"type"`
			SHA  string `json:"sha"`
		} `json:"object"`
	}
	endpoint := c.repositoryEndpoint(r.Lookup.Repository) + "/git/ref/heads/" + r.Lookup.HeadRef()
	if err := c.readJSON(ctx, endpoint, &observed); err != nil {
		return err
	}
	if observed.Ref != "refs/heads/"+r.Lookup.HeadRef() || observed.Object.Type != "commit" || observed.Object.SHA != r.HeadOID {
		return domain.ErrConflict
	}
	return nil
}
