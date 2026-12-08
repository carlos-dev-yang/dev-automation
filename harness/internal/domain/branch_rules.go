package domain

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// BranchRule preserves provider parameters, including unknown rule types. A
// reader does not interpret an unknown restriction as an absent restriction.
type BranchRule struct {
	Type       string          `json:"type"`
	RulesetID  int64           `json:"ruleset_id"`
	SourceType string          `json:"ruleset_source_type"`
	Source     string          `json:"ruleset_source"`
	Parameters json.RawMessage `json:"parameters,omitempty"`
}

func (r BranchRule) Valid(repository PRRepository) bool {
	if !repository.Valid() || r.RulesetID <= 0 || !validCheckContext(r.Type) || !validCheckContext(r.SourceType) || !validCheckContext(r.Source) {
		return false
	}
	if r.SourceType == "Repository" && !strings.EqualFold(r.Source, repository.Owner+"/"+repository.Name) || r.SourceType == "Organization" && !strings.EqualFold(r.Source, repository.Owner) {
		return false
	}
	if len(r.Parameters) == 0 {
		return true
	}
	// Keep exact numeric values and unfamiliar keys; reject ambiguous or oversized
	// objects rather than silently erasing their requirements.
	raw := bytes.TrimSpace(r.Parameters)
	if len(raw) == 0 || raw[0] != '{' && string(raw) != "null" {
		return false
	}
	var parameters map[string]any
	return DecodeStrictBounded(raw, &parameters, 64<<10) == nil
}

func (r BranchRule) Identity() string {
	return r.SourceType + "/" + strings.ToLower(r.Source) + "/" + strconv.FormatInt(r.RulesetID, 10) + "/" + r.Type
}

// BranchRulesObservation is an active ruleset list for a branch name. It does
// not include classic protection or actor bypass and is not enforcement proof.
type BranchRulesObservation struct {
	Repository      PRRepository `json:"repository"`
	Branch          string       `json:"branch"`
	Scope           string       `json:"scope"`
	Rules           []BranchRule `json:"rules"`
	ObservedAt      int64        `json:"observed_at"`
	ProviderVersion string       `json:"provider_version"`
}

func (o BranchRulesObservation) Valid() bool {
	if !(BranchProtectionRequest{Repository: o.Repository, Branch: o.Branch}).Valid() || o.Scope != "active_rulesets" || o.Rules == nil || len(o.Rules) >= 1000 || o.ObservedAt <= 0 || o.ProviderVersion == "" {
		return false
	}
	seen := map[string]bool{}
	for _, r := range o.Rules {
		if !r.Valid(o.Repository) || seen[r.Identity()] {
			return false
		}
		seen[r.Identity()] = true
	}
	return true
}
