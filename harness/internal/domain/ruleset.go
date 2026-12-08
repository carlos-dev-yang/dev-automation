package domain

import "encoding/json"

type RulesetRequest struct {
	Repository PRRepository `json:"repository"`
	ID         int64        `json:"id"`
}

func (r RulesetRequest) Valid() bool { return r.Repository.Valid() && r.ID > 0 }

type RulesetRule struct {
	Type       string          `json:"type"`
	Parameters json.RawMessage `json:"parameters,omitempty"`
}

type RulesetBypassActor struct {
	ActorType  string `json:"actor_type"`
	ActorID    *int64 `json:"actor_id"`
	BypassMode string `json:"bypass_mode"`
}

func (a RulesetBypassActor) Valid() bool {
	if !validCheckContext(a.ActorType) || !validCheckContext(a.BypassMode) || a.ActorID != nil && *a.ActorID <= 0 {
		return false
	}
	switch a.ActorType {
	case "Integration", "RepositoryRole", "Team", "User":
		return a.ActorID != nil
	case "DeployKey":
		return a.ActorID == nil
	default:
		return true // Unknown types/modes are facts, never an exemption verdict.
	}
}

// RulesetObservation records one known ruleset, not its applicability to a
// branch or the current caller's bypass authority. Nil BypassActors is unknown;
// a non-nil empty list is the server's explicit absence of bypass actors.
type RulesetObservation struct {
	Repository      PRRepository         `json:"repository"`
	ID              int64                `json:"id"`
	Name            string               `json:"name"`
	Target          string               `json:"target"`
	SourceType      string               `json:"source_type"`
	Source          string               `json:"source"`
	Enforcement     string               `json:"enforcement"`
	BypassActors    []RulesetBypassActor `json:"bypass_actors"`
	Conditions      json.RawMessage      `json:"conditions,omitempty"`
	Rules           []RulesetRule        `json:"rules"`
	ObservedAt      int64                `json:"observed_at"`
	ProviderVersion string               `json:"provider_version"`
}

func (o RulesetObservation) Valid() bool {
	if o.ID <= 0 || !validCheckContext(o.Name) || !validCheckContext(o.Target) || !validCheckContext(o.Enforcement) || !validRuleSource(o.Repository, o.SourceType, o.Source) || !validRuleParameters(o.Conditions) || o.Rules == nil || len(o.Rules) > 1000 || len(o.BypassActors) > 1000 || o.ObservedAt <= 0 || o.ProviderVersion == "" {
		return false
	}
	seen := map[string]bool{}
	for _, rule := range o.Rules {
		if !validCheckContext(rule.Type) || !validRuleParameters(rule.Parameters) || seen[rule.Type] {
			return false
		}
		seen[rule.Type] = true
	}
	for _, actor := range o.BypassActors {
		if !actor.Valid() {
			return false
		}
	}
	return true
}
