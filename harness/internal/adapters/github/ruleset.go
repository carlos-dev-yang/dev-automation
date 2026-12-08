package github

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ruleset struct {
	ID           int64                       `json:"id"`
	Name         string                      `json:"name"`
	Target       string                      `json:"target"`
	SourceType   string                      `json:"source_type"`
	Source       string                      `json:"source"`
	Enforcement  string                      `json:"enforcement"`
	BypassActors []domain.RulesetBypassActor `json:"bypass_actors"`
	Conditions   json.RawMessage             `json:"conditions"`
	Rules        []domain.RulesetRule        `json:"rules"`
}

// ReadRuleset retains hidden bypass fields as unknown. The server only returns
// bypass_actors to callers with sufficient access; read permission is not proof
// of an empty bypass policy. URLs from provider responses are never followed.
func (c *Client) ReadRuleset(ctx context.Context, r domain.RulesetRequest) (domain.RulesetObservation, error) {
	if !r.Valid() {
		return domain.RulesetObservation{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.RulesetObservation{}, err
	}
	var dto ruleset
	if err := c.readJSON(bounded, c.repositoryEndpoint(r.Repository)+"/rulesets/"+strconv.FormatInt(r.ID, 10)+"?includes_parents=true", &dto); err != nil {
		return domain.RulesetObservation{}, err
	}
	o := domain.RulesetObservation{Repository: r.Repository, ID: dto.ID, Name: dto.Name, Target: dto.Target, SourceType: dto.SourceType, Source: dto.Source, Enforcement: dto.Enforcement, BypassActors: dto.BypassActors, Conditions: dto.Conditions, Rules: dto.Rules, ObservedAt: time.Now().UnixMilli(), ProviderVersion: apiVersion}
	if dto.ID != r.ID || !o.Valid() {
		return domain.RulesetObservation{}, &domain.PRReadFailure{Code: "invalid_ruleset"}
	}
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.RulesetObservation{}, err
	}
	return o, nil
}
