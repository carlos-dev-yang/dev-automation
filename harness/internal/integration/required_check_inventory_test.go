package integration_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestRequiredCheckInventoryPreservesServerRequirementsOutsideDeclaredPolicy(t *testing.T) {
	state, _, _, provider, _, run, publish := acceptanceFixture(t)
	reader := baselineReader(provider.observation.Repository, "ruleset")
	classic := baselineReader(provider.observation.Repository, "classic")
	reader.classic = classic.classic
	otherApp := int64(27)
	reader.classic.Checks.Contexts = append(reader.classic.Checks.Contexts, "legacy-ci")
	reader.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"harness/acceptance","integration_id":19},{"context":"security","integration_id":27}]}`)
	// Bypass is not permission to omit a requirement. Qualification decides
	// actor restrictions separately; inventory preserves all applied layers.
	reader.detail.BypassActors = []domain.RulesetBypassActor{{ActorType: "Integration", ActorID: &otherApp, BypassMode: "pull_request"}}
	syncBaselineRules(reader)
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
	c := domain.ProtectionObserveCommand{CommandID: "inventory", ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "collect full required status-check set"}
	r, err := svc.ObserveIntegrationProtection(t.Context(), "owner", c)
	if err != nil || r.RequiredChecks == nil || r.RequiredChecks.Status != "complete" || len(r.RequiredChecks.Requirements) != 4 || len(r.RequiredChecks.Failures) != 0 {
		t.Fatal(r.RequiredChecks, err)
	}
	foundLegacy, foundSecurity := false, false
	for _, required := range r.RequiredChecks.Requirements {
		if required.Name == "legacy-ci" && required.Source == "classic" && required.AppID == nil {
			foundLegacy = true
		}
		if required.Name == "security" && required.RulesetID == 51 && required.AppID != nil && *required.AppID == 27 {
			foundSecurity = true
		}
	}
	if !foundLegacy || !foundSecurity {
		t.Fatal("undeclared or unbound requirements disappeared", r.RequiredChecks)
	}
	reads := reader.calls
	again, err := svc.ObserveIntegrationProtection(t.Context(), "owner", c)
	if err != nil || !reflect.DeepEqual(again, r) || reader.calls != reads {
		t.Fatal(again, err)
	}
	tampered := r
	tampered.RequiredChecks = new(domain.RequiredCheckInventory)
	*tampered.RequiredChecks = *r.RequiredChecks
	tampered.RequiredChecks.Requirements = r.RequiredChecks.Requirements[:1]
	err = state.Transact(t.Context(), func(tx ports.StateTx) error {
		_, err := tx.InsertProtectionObservation(t.Context(), tampered)
		return err
	})
	if !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("invented complete inventory persisted", err)
	}
	actual, err := state.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(actual, run) || provider.writes != 0 {
		t.Fatal("inventory granted execution", actual, err)
	}
	// Old receipts remain old facts, not silently reinterpreted on read.
	legacy := r
	legacy.RequiredChecks = nil
	legacy.Command.CommandID = "old-receipt"
	if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
		_, err := tx.InsertProtectionObservation(t.Context(), legacy)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	old, err := svc.ReadIntegrationProtection(t.Context(), "owner", domain.ProtectionObservationQuery{ProjectID: "p", RemoteID: "origin", CommandID: "old-receipt"})
	if err != nil || old.RequiredChecks != nil {
		t.Fatal("historical inventory invented", old, err)
	}
}

func TestRequiredCheckInventoryDistinguishesAbsentIncompleteAndAdditionalRules(t *testing.T) {
	for _, mode := range []string{"explicit_absence", "missing_classic", "inaccessible_classic", "missing_check_list", "unknown_parameter", "loose_checks", "any_app", "additional_rule", "source_changed", "policy_changed"} {
		t.Run(mode, func(t *testing.T) {
			state, _, _, provider, _, _, publish := acceptanceFixture(t)
			reader := baselineReader(provider.observation.Repository, "ruleset")
			reader.classic.ChecksAbsent = true
			switch mode {
			case "missing_classic":
				reader.classic.ChecksAbsent = false
			case "inaccessible_classic":
				reader.classicError = true
			case "missing_check_list":
				reader.classic.ChecksAbsent = false
				reader.classic.Checks = &domain.ProtectedChecks{Contexts: []string{"legacy-ci"}}
			case "unknown_parameter":
				reader.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[],"future_check_selector":"security"}`)
			case "loose_checks":
				reader.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":false,"required_status_checks":[{"context":"ci","integration_id":27}]}`)
			case "any_app":
				reader.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"ci","integration_id":-1}]}`)
			case "additional_rule":
				reader.detail.Rules = append(reader.detail.Rules, domain.RulesetRule{Type: "workflows", Parameters: []byte(`{"workflows":[]}`)})
			}
			syncBaselineRules(reader)
			svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
			if mode == "source_changed" {
				reader.beforeDetail = func() { reader.detail.Rules[0].Parameters = []byte(`{"required_status_checks":[]}`) }
			}
			if mode == "policy_changed" {
				reader.beforeDetail = func() {
					reader.beforeDetail = nil
					policy, err := svc.ReadIntegrationPolicy(t.Context(), "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
					if err != nil {
						t.Fatal(err)
					}
					c := policy.Command
					c.CommandID, c.ExpectedRevision, c.Definition.MergeStrategy = "changed", policy.Revision, "squash"
					if _, err := svc.SetIntegrationPolicy(t.Context(), "owner", c); err != nil {
						t.Fatal(err)
					}
				}
			}
			r, err := svc.ObserveIntegrationProtection(t.Context(), "owner", domain.ProtectionObserveCommand{CommandID: mode, ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "observe uncertainty"})
			complete := mode == "explicit_absence" || mode == "loose_checks" || mode == "any_app" || mode == "additional_rule"
			if err != nil || r.RequiredChecks == nil || (r.RequiredChecks.Status == "complete") != complete || (len(r.RequiredChecks.Failures) == 0) != complete {
				t.Fatal(r.RequiredChecks, err)
			}
			if mode == "any_app" && (len(r.RequiredChecks.Requirements) != 1 || r.RequiredChecks.Requirements[0].AppID != nil) {
				t.Fatal("unbound App invented", r.RequiredChecks)
			}
			if mode == "additional_rule" && len(r.RequiredChecks.OtherRules) != 4 {
				t.Fatal("additional server requirements hidden", r.RequiredChecks)
			}
		})
	}
}
