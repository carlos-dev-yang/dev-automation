package domain

import "encoding/json"

// BaselineAssessment is a versioned assessment of historical server structure.
// Even confirmed is not current candidate acceptance, actor approval, effective
// required-check coverage, or permission to publish/merge. Unknown or bypassable
// layers supply no guarantee; another unbypassable layer may supply it instead.
type BaselineAssessment struct {
	Version          string            `json:"version"`
	Scope            string            `json:"scope"`
	RequestedMode    string            `json:"requested_mode"`
	Status           string            `json:"status"`
	PRRequired       bool              `json:"pr_required"`
	ForcePushBlocked bool              `json:"force_push_blocked"`
	DeletionBlocked  bool              `json:"deletion_blocked"`
	MissingChecks    []TrustedCheck    `json:"missing_checks"`
	Witnesses        []BaselineWitness `json:"witnesses"`
	Failures         []string          `json:"failures"`
}
type BaselineWitness struct {
	Source    string        `json:"source"`
	RulesetID int64         `json:"ruleset_id,omitempty"`
	Rule      string        `json:"rule"`
	Check     *TrustedCheck `json:"check,omitempty"`
}

func AssessProtectionBaseline(r ProtectionObservation) BaselineAssessment {
	a := BaselineAssessment{Version: "baseline-structure-v1", Scope: "server_baseline_structure", RequestedMode: r.Policy.Command.Definition.RequestedBaselineMode, Status: "unconfirmed", MissingChecks: []TrustedCheck{}, Witnesses: []BaselineWitness{}, Failures: []string{}}
	if !r.validFacts() {
		a.Failures = append(a.Failures, "invalid_facts")
		return a
	}
	if a.RequestedMode != "enforced" {
		a.Status = "not_requested"
		return a
	}
	if !r.BasisCurrent {
		a.Failures = append(a.Failures, "policy_basis_changed")
	}
	if len(a.Failures) != 0 {
		return a
	}
	checks := map[TrustedCheck]bool{}
	classic, rulesets := r.matchingClassicSource(), r.matchingRulesetSources()
	for _, failure := range r.Failures {
		if failure.Component == "classic" {
			classic = false
		} else {
			rulesets = false
		}
	}
	if classic {
		a.classicWitnesses(r.Classic, checks)
	}
	if rulesets {
		for _, detail := range r.Rulesets {
			a.rulesetWitnesses(detail, checks)
		}
	}
	if !a.PRRequired {
		a.Failures = append(a.Failures, "pull_request_not_enforced")
	}
	if !a.ForcePushBlocked {
		a.Failures = append(a.Failures, "force_push_not_blocked")
	}
	if !a.DeletionBlocked {
		a.Failures = append(a.Failures, "deletion_not_blocked")
	}
	for _, check := range r.Policy.Command.Definition.RequiredChecks {
		if !checks[check] {
			a.MissingChecks = append(a.MissingChecks, check)
		}
	}
	if len(a.MissingChecks) > 0 {
		a.Failures = append(a.Failures, "trusted_strict_checks_not_enforced")
	}
	if len(a.Failures) == 0 {
		a.Status = "confirmed"
	}
	return a
}
func (a *BaselineAssessment) witness(source string, id int64, rule string, check *TrustedCheck) {
	a.Witnesses = append(a.Witnesses, BaselineWitness{Source: source, RulesetID: id, Rule: rule, Check: check})
	switch rule {
	case "pull_request":
		a.PRRequired = true
	case "non_fast_forward":
		a.ForcePushBlocked = true
	case "deletion":
		a.DeletionBlocked = true
	}
}
func knownBool(v *bool, want bool) bool { return v != nil && *v == want }
func noProtectionActors(a *ProtectionActors) bool {
	return a != nil && a.Users != nil && a.Teams != nil && a.Apps != nil && len(a.Users)+len(a.Teams)+len(a.Apps) == 0
}
func (a *BaselineAssessment) classicWitnesses(c *BranchProtectionObservation, checks map[TrustedCheck]bool) {
	if c == nil || !knownBool(c.EnforceAdmins, true) {
		return
	}
	if knownBool(c.AllowForcePushes, false) {
		a.witness("classic", 0, "non_fast_forward", nil)
	}
	if knownBool(c.AllowDeletions, false) {
		a.witness("classic", 0, "deletion", nil)
	}
	if c.Reviews != nil && c.Reviews.Count != nil && noProtectionActors(c.Reviews.Bypass) {
		a.witness("classic", 0, "pull_request", nil)
	}
	if c.Checks == nil || !knownBool(c.Checks.Strict, true) {
		return
	}
	for _, required := range c.Checks.Checks {
		if required.AppID == nil {
			continue
		}
		check := TrustedCheck{Name: required.Context, AppID: *required.AppID}
		if check.Valid() {
			checks[check] = true
			a.witness("classic", 0, "required_status_checks", &check)
		}
	}
}
func (a *BaselineAssessment) rulesetWitnesses(r RulesetObservation, checks map[TrustedCheck]bool) {
	if r.BypassActors == nil || len(r.BypassActors) != 0 || r.SourceType != "Repository" && r.SourceType != "Organization" {
		return
	}
	for _, rule := range r.Rules {
		switch rule.Type {
		case "pull_request", "non_fast_forward", "deletion":
			a.witness(r.SourceType+":"+r.Source, r.ID, rule.Type, nil)
		case "required_status_checks":
			for _, check := range strictRulesetChecks(rule.Parameters) {
				checks[check] = true
				a.witness(r.SourceType+":"+r.Source, r.ID, rule.Type, &check)
			}
		}
	}
}

// Interpret only known fields; preserve the original parameters in the parent
// observation. An unknown field is not an unknown restriction declared satisfied.
func strictRulesetChecks(raw json.RawMessage) []TrustedCheck {
	var fields map[string]json.RawMessage
	if DecodeStrict(raw, &fields) != nil {
		return nil
	}
	var strict bool
	if DecodeStrict(fields["strict_required_status_checks_policy"], &strict) != nil || !strict {
		return nil
	}
	if exception, ok := fields["do_not_enforce_on_create"]; ok {
		var enabled bool
		if string(exception) == "null" || DecodeStrict(exception, &enabled) != nil || enabled {
			return nil
		}
	}
	var required []struct {
		Context       string `json:"context"`
		IntegrationID *int64 `json:"integration_id"`
	}
	if DecodeStrict(fields["required_status_checks"], &required) != nil || required == nil || len(required) > 1000 {
		return nil
	}
	result := []TrustedCheck{}
	seen := map[string]bool{}
	for _, item := range required {
		if !validCheckContext(item.Context) || seen[item.Context] {
			return nil
		}
		seen[item.Context] = true
		// Unbound sources remain required server facts but do not supply trusted
		// guarantees. They cannot be used as substitutes for a declared App.
		if item.IntegrationID != nil {
			check := TrustedCheck{Name: item.Context, AppID: *item.IntegrationID}
			if check.Valid() {
				result = append(result, check)
			}
		}
	}
	return result
}
