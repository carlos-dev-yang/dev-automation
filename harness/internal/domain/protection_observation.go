package domain

import (
	"encoding/hex"
	"reflect"
	"strings"
)

type ProtectionObserveCommand struct {
	CommandID      string `json:"command_id"`
	ProjectID      string `json:"project_id"`
	RemoteID       string `json:"remote_id"`
	PolicyRevision int64  `json:"policy_revision"`
	PolicyHash     string `json:"policy_hash"`
	Reason         string `json:"reason"`
}

func (c ProtectionObserveCommand) Validate() error {
	q := ProtectionObservationQuery{ProjectID: c.ProjectID, RemoteID: c.RemoteID, CommandID: c.CommandID}
	_, err := hex.DecodeString(c.PolicyHash)
	if !q.Valid() || c.PolicyRevision <= 0 || len(c.PolicyHash) != 64 || err != nil || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return nil
}

type ProtectionObservationQuery struct {
	ProjectID string `json:"project_id"`
	RemoteID  string `json:"remote_id"`
	CommandID string `json:"command_id"`
}

func (q ProtectionObservationQuery) Valid() bool {
	return ValidProjectID(q.ProjectID) && scopeName.MatchString(q.RemoteID) && strings.TrimSpace(q.CommandID) != "" && len(q.CommandID) <= 256
}

type ProtectionReadFailure struct {
	Component string `json:"component"`
	RulesetID int64  `json:"ruleset_id,omitempty"`
	Code      string `json:"code"`
}

// ProtectionObservation is a historical collection of server facts bound to a
// local declaration. SourcesConsistent is not enforcement qualification: hidden
// bypass, unknown rules, actor authority and candidate acceptance remain separate.
type ProtectionObservation struct {
	RequiredChecks     *RequiredCheckInventory      `json:"required_checks,omitempty"`
	BaselineAssessment *BaselineAssessment          `json:"baseline_assessment,omitempty"`
	Sequence           int64                        `json:"sequence"`
	Scope              string                       `json:"scope"`
	Owner              string                       `json:"owner"`
	Command            ProtectionObserveCommand     `json:"command"`
	Policy             IntegrationPolicyRecord      `json:"policy"`
	Classic            *BranchProtectionObservation `json:"classic,omitempty"`
	ActiveBefore       *BranchRulesObservation      `json:"active_before,omitempty"`
	ActiveAfter        *BranchRulesObservation      `json:"active_after,omitempty"`
	Rulesets           []RulesetObservation         `json:"rulesets"`
	Failures           []ProtectionReadFailure      `json:"failures"`
	BasisCurrent       bool                         `json:"basis_current"`
	SourcesConsistent  bool                         `json:"sources_consistent"`
	StartedAt          int64                        `json:"started_at"`
	CompletedAt        int64                        `json:"completed_at"`
}

func (r ProtectionObservation) Valid() bool {
	if !r.validFacts() {
		return false
	}
	return (r.BaselineAssessment == nil || reflect.DeepEqual(*r.BaselineAssessment, AssessProtectionBaseline(r))) &&
		(r.RequiredChecks == nil || reflect.DeepEqual(*r.RequiredChecks, CollectRequiredChecks(r)))
}
func (r ProtectionObservation) validFacts() bool {
	c, p := r.Command, r.Policy
	if c.Validate() != nil || !p.Valid() || r.Scope != "server_protection_facts" || r.Owner != p.Owner || c.ProjectID != p.Project.ID || c.RemoteID != p.Command.RemoteID || c.PolicyRevision != p.Revision || c.PolicyHash != p.Hash || r.StartedAt <= 0 || r.CompletedAt < r.StartedAt || len(r.Rulesets) > 16 || len(r.Failures) > 32 {
		return false
	}
	if r.Classic != nil && !r.Classic.Valid() || r.ActiveBefore != nil && !r.ActiveBefore.Valid() || r.ActiveAfter != nil && !r.ActiveAfter.Valid() {
		return false
	}
	for _, detail := range r.Rulesets {
		if !detail.Valid() {
			return false
		}
	}
	for _, f := range r.Failures {
		if !validCheckContext(f.Component) || !validCheckContext(f.Code) || f.RulesetID < 0 {
			return false
		}
	}
	return r.SourcesConsistent == r.MatchingSources()
}
func (r ProtectionObservation) MatchingSources() bool {
	return len(r.Failures) == 0 && r.matchingClassicSource() && r.matchingRulesetSources()
}
func (r ProtectionObservation) matchingClassicSource() bool {
	repository := r.Policy.Repository.Registration.Repository
	branch := strings.TrimPrefix(r.Policy.Repository.Remote.Registration.StableRef, "refs/heads/")
	return r.Classic != nil && r.Classic.Valid() && r.Classic.Repository == repository && r.Classic.Branch == branch
}
func (r ProtectionObservation) matchingRulesetSources() bool {
	repository := r.Policy.Repository.Registration.Repository
	branch := strings.TrimPrefix(r.Policy.Repository.Remote.Registration.StableRef, "refs/heads/")
	if r.ActiveBefore == nil || r.ActiveAfter == nil {
		return false
	}
	a, b := r.ActiveBefore, r.ActiveAfter
	if !a.Valid() || !b.Valid() || a.Repository != repository || b.Repository != repository || a.Branch != branch || b.Branch != branch || !sameBranchRules(a.Rules, b.Rules) {
		return false
	}
	grouped := map[int64][]BranchRule{}
	for _, rule := range a.Rules {
		grouped[rule.RulesetID] = append(grouped[rule.RulesetID], rule)
	}
	if len(grouped) != len(r.Rulesets) {
		return false
	}
	for _, detail := range r.Rulesets {
		rules, ok := grouped[detail.ID]
		if !ok || !detail.Valid() || detail.Repository != repository || detail.Target != "branch" || detail.Enforcement != "active" || len(rules) != len(detail.Rules) {
			return false
		}
		matched := []BranchRule{}
		for _, rule := range detail.Rules {
			matched = append(matched, BranchRule{Type: rule.Type, Parameters: rule.Parameters, RulesetID: detail.ID, SourceType: detail.SourceType, Source: detail.Source})
		}
		if !sameBranchRules(rules, matched) {
			return false
		}
		delete(grouped, detail.ID)
	}
	return len(grouped) == 0
}
func sameBranchRules(a, b []BranchRule) bool {
	if len(a) != len(b) {
		return false
	}
	byID := map[string]BranchRule{}
	for _, r := range a {
		byID[r.Identity()] = r
	}
	for _, r := range b {
		prior, ok := byID[r.Identity()]
		if !ok || !sameRuleParameters(prior.Parameters, r.Parameters) {
			return false
		}
		delete(byID, r.Identity())
	}
	return len(byID) == 0
}
func sameRuleParameters(a, b []byte) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	var first, second any
	return DecodeStrict(a, &first) == nil && DecodeStrict(b, &second) == nil && reflect.DeepEqual(first, second)
}
