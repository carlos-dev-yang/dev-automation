package domain

import (
	"cmp"
	"encoding/json"
	"slices"
)

type ServerRequiredCheck struct {
	Name      string `json:"name"`
	AppID     *int64 `json:"app_id"`
	Source    string `json:"source"`
	RulesetID int64  `json:"ruleset_id,omitempty"`
}

type ServerRuleReference struct {
	Source    string `json:"source"`
	RulesetID int64  `json:"ruleset_id"`
	Type      string `json:"type"`
}

// RequiredCheckInventory covers required_status_checks on the observed branch.
// It does not decide bypass, required workflows, reviews or candidate success.
// Same-name requirements from different layers remain separate source facts.
type RequiredCheckInventory struct {
	Version      string                `json:"version"`
	Scope        string                `json:"scope"`
	Status       string                `json:"status"`
	Requirements []ServerRequiredCheck `json:"requirements"`
	OtherRules   []ServerRuleReference `json:"other_rules"`
	Failures     []string              `json:"failures"`
}

func CollectRequiredChecks(r ProtectionObservation) RequiredCheckInventory {
	a := RequiredCheckInventory{Version: "required-status-checks-v1", Scope: "server_required_status_checks", Status: "incomplete", Requirements: []ServerRequiredCheck{}, OtherRules: []ServerRuleReference{}, Failures: []string{}}
	if !r.validFacts() {
		a.fail("invalid_facts")
		return a
	}
	if r.Policy.Command.Definition.RequestedBaselineMode != "enforced" {
		a.Status = "not_requested"
		return a
	}
	if !r.BasisCurrent || !r.SourcesConsistent {
		a.fail("sources_or_policy_unconfirmed")
		return a
	}
	a.collectClassic(r.Classic)
	for _, source := range r.Rulesets {
		for _, rule := range source.Rules {
			if rule.Type != "required_status_checks" {
				if len(a.OtherRules) >= 1024 {
					a.fail("other_rule_limit")
					continue
				}
				a.OtherRules = append(a.OtherRules, ServerRuleReference{Source: source.SourceType + ":" + source.Source, RulesetID: source.ID, Type: rule.Type})
				continue
			}
			checks, ok := inventoryRulesetChecks(rule.Parameters)
			if !ok {
				a.fail("ruleset_checks_uninterpreted")
				continue
			}
			for _, check := range checks {
				a.add(check.Context, check.AppID, source.SourceType+":"+source.Source, source.ID)
			}
		}
	}
	slices.SortFunc(a.Requirements, func(x, y ServerRequiredCheck) int {
		return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.Source, y.Source), cmp.Compare(x.RulesetID, y.RulesetID))
	})
	slices.SortFunc(a.OtherRules, func(x, y ServerRuleReference) int {
		return cmp.Or(cmp.Compare(x.Source, y.Source), cmp.Compare(x.RulesetID, y.RulesetID), cmp.Compare(x.Type, y.Type))
	})
	if len(a.Failures) == 0 {
		a.Status = "complete"
	}
	return a
}

func (a *RequiredCheckInventory) fail(code string) {
	if !slices.Contains(a.Failures, code) {
		a.Failures = append(a.Failures, code)
	}
}

func (a *RequiredCheckInventory) add(name string, app *int64, source string, id int64) {
	if len(a.Requirements) >= 1024 {
		a.fail("requirement_limit")
		return
	}
	var bound *int64
	if app != nil && *app > 0 {
		value := *app
		bound = &value
	}
	a.Requirements = append(a.Requirements, ServerRequiredCheck{Name: name, AppID: bound, Source: source, RulesetID: id})
}

func (a *RequiredCheckInventory) collectClassic(c *BranchProtectionObservation) {
	if c == nil || c.Checks == nil && !c.ChecksAbsent {
		a.fail("classic_checks_unobserved")
		return
	}
	if c.ChecksAbsent {
		return
	}
	checks := c.Checks
	if checks.Checks == nil || checks.Contexts == nil {
		a.fail("classic_check_list_incomplete")
		return
	}
	seen := map[string]bool{}
	for _, check := range checks.Checks {
		a.add(check.Context, check.AppID, "classic", 0)
		seen[check.Context] = true
	}
	for _, name := range checks.Contexts {
		if !seen[name] {
			a.add(name, nil, "classic", 0)
		}
	}
}

func inventoryRulesetChecks(raw json.RawMessage) ([]RequiredAppCheck, bool) {
	var p struct {
		Strict   *bool `json:"strict_required_status_checks_policy"`
		OnCreate *bool `json:"do_not_enforce_on_create"`
		Checks   []struct {
			Context string `json:"context"`
			AppID   *int64 `json:"integration_id"`
		} `json:"required_status_checks"`
	}
	if DecodeStrict(raw, &p) != nil || p.Strict == nil || p.Checks == nil || len(p.Checks) > 1000 {
		return nil, false
	}
	seen := map[string]bool{}
	result := []RequiredAppCheck{}
	for _, check := range p.Checks {
		if !validCheckContext(check.Context) || seen[check.Context] || check.AppID != nil && *check.AppID != -1 && *check.AppID <= 0 {
			return nil, false
		}
		seen[check.Context] = true
		result = append(result, RequiredAppCheck{Context: check.Context, AppID: check.AppID})
	}
	return result, true
}
