package github

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type checkPublishBody struct {
	Name       string             `json:"name"`
	HeadSHA    string             `json:"head_sha"`
	ExternalID string             `json:"external_id"`
	Status     string             `json:"status"`
	Conclusion string             `json:"conclusion"`
	Output     checkPublishOutput `json:"output"`
}
type checkPublishOutput struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// PublishCheck performs one POST. It must never be called to reconcile an
// earlier uncertain write. A GitHub App credential is required by the provider;
// a valid response must also match the independently approved App ID.
func (c *Client) PublishCheck(ctx context.Context, r domain.RemoteCheckPublishRequest) (domain.RemoteCheckPublishResult, error) {
	var result domain.RemoteCheckPublishResult
	if !r.Valid() {
		return result, &domain.RemoteCheckNotSent{Cause: domain.ErrInvalidRequest}
	}
	if c.token == "" {
		return result, &domain.RemoteCheckNotSent{Cause: domain.ErrUnauthorized}
	}
	bounded, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return result, &domain.RemoteCheckNotSent{Cause: err}
	}
	body, err := json.Marshal(checkPublishBody{Name: r.Name, HeadSHA: r.HeadOID, ExternalID: r.ExternalID, Status: "completed", Conclusion: r.Conclusion, Output: checkPublishOutput{Title: r.Name, Summary: r.Summary}})
	if err != nil {
		return result, &domain.RemoteCheckNotSent{Cause: domain.ErrInvalidRequest}
	}
	var dto checkRun
	if err := c.requestJSON(bounded, http.MethodPost, c.repositoryEndpoint(r.Repository)+"/check-runs", body, http.StatusCreated, &dto); err != nil {
		return result, err
	}
	if dto.ID <= 0 {
		return result, &domain.PRReadFailure{Code: "invalid_check"}
	}
	result.CheckID = dto.ID
	observed, err := c.readCheckObservation(bounded, domain.RemoteCheckRequest{Repository: r.Repository, ID: dto.ID}, dto)
	if err != nil {
		return result, err
	}
	result.Observation = &observed
	if observed.AppID != r.AppID || observed.Name != r.Name || observed.HeadOID != r.HeadOID || observed.ExternalID != r.ExternalID || observed.Status != "completed" || observed.Conclusion != r.Conclusion {
		return result, domain.ErrConflict
	}
	return result, nil
}
