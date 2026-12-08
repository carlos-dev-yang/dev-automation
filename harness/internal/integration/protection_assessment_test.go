package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func baselineReader(repository domain.PRRepository, kind string) *protectionReader {
	r := protectionReaderFixture(repository)
	if kind == "classic" {
		r.active.Rules = []domain.BranchRule{}
		enabled, disabled, appID, count := true, false, int64(19), 0
		r.classic.EnforceAdmins = &enabled
		r.classic.AllowForcePushes, r.classic.AllowDeletions = &disabled, &disabled
		r.classic.Reviews = &domain.ProtectedReviews{Count: &count, Bypass: &domain.ProtectionActors{Users: []int64{}, Teams: []int64{}, Apps: []int64{}}}
		r.classic.Checks = &domain.ProtectedChecks{Strict: &enabled, Contexts: []string{"harness/acceptance"}, Checks: []domain.RequiredAppCheck{{Context: "harness/acceptance", AppID: &appID}}}
	} else {
		r.detail.BypassActors = []domain.RulesetBypassActor{}
		for _, name := range []string{"pull_request", "non_fast_forward", "deletion"} {
			r.detail.Rules = append(r.detail.Rules, domain.RulesetRule{Type: name})
		}
		syncBaselineRules(r)
	}
	return r
}
func syncBaselineRules(r *protectionReader) {
	r.active.Rules = []domain.BranchRule{}
	for _, rule := range r.detail.Rules {
		r.active.Rules = append(r.active.Rules, domain.BranchRule{Type: rule.Type, Parameters: rule.Parameters, RulesetID: r.detail.ID, SourceType: r.detail.SourceType, Source: r.detail.Source})
	}
}
func TestProtectionAssessmentBindsBaselineProofWithoutGrantingRunAuthority(t *testing.T) {
	for _, kind := range []string{"classic", "ruleset", "ruleset_only", "additional_rule", "layered"} {
		t.Run(kind, func(t *testing.T) {
			state, _, _, provider, _, run, publish := acceptanceFixture(t)
			reader := baselineReader(provider.observation.Repository, kind)
			if kind == "ruleset_only" {
				reader.classicError = true
			}
			if kind == "additional_rule" {
				reader.detail.Rules = append(reader.detail.Rules, domain.RulesetRule{Type: "future_requirement", Parameters: []byte(`{"minimum":7}`)})
				syncBaselineRules(reader)
			}
			if kind == "layered" {
				// Neither layer alone supplies every guarantee. Only classic supplies PR;
				// the no-bypass ruleset still supplies strict checks and ref protections.
				classic := baselineReader(provider.observation.Repository, "classic")
				reader.classic = classic.classic
				reader.classic.Checks = nil
				reader.classic.AllowForcePushes, reader.classic.AllowDeletions = nil, nil
				reader.detail.Rules = append(reader.detail.Rules[:1], reader.detail.Rules[2:]...)
				syncBaselineRules(reader)
			}
			svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
			command := domain.ProtectionObserveCommand{CommandID: "baseline", ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "confirm fixed policy structure"}
			receipt, err := svc.ObserveIntegrationProtection(t.Context(), "owner", command)
			if err != nil || receipt.BaselineAssessment == nil || receipt.BaselineAssessment.Status != "confirmed" || !receipt.BaselineAssessment.PRRequired || !receipt.BaselineAssessment.ForcePushBlocked || !receipt.BaselineAssessment.DeletionBlocked || len(receipt.BaselineAssessment.MissingChecks) != 0 || len(receipt.BaselineAssessment.Witnesses) == 0 {
				t.Fatal(receipt, err)
			}
			reads := reader.calls
			again, err := svc.ObserveIntegrationProtection(t.Context(), "owner", command)
			if err != nil || !reflect.DeepEqual(again, receipt) || reads != reader.calls {
				t.Fatal(again, err)
			}
			// The stored assessment is bound to its facts, not a trusted supplied PASS.
			tampered := receipt
			tampered.BaselineAssessment = new(domain.BaselineAssessment)
			*tampered.BaselineAssessment = *receipt.BaselineAssessment
			tampered.BaselineAssessment.PRRequired = false
			err = state.Transact(t.Context(), func(tx ports.StateTx) error {
				_, err := tx.InsertProtectionObservation(t.Context(), tampered)
				return err
			})
			if !errors.Is(err, domain.ErrInvalidRequest) {
				t.Fatal("inconsistent assessment accepted", err)
			}
			if kind == "classic" {
				legacy := receipt
				legacy.BaselineAssessment = nil
				legacy.Command.CommandID = "historical-facts-only"
				if err := state.Transact(t.Context(), func(tx ports.StateTx) error {
					_, err := tx.InsertProtectionObservation(t.Context(), legacy)
					return err
				}); err != nil {
					t.Fatal(err)
				}
				historical, err := svc.ReadIntegrationProtection(t.Context(), "owner", domain.ProtectionObservationQuery{ProjectID: "p", RemoteID: "origin", CommandID: legacy.Command.CommandID})
				if err != nil || historical.BaselineAssessment != nil {
					t.Fatal("historical facts silently reassessed", historical, err)
				}
			}
			actual, err := state.ReadRun(t.Context(), run.ID)
			if err != nil || !reflect.DeepEqual(actual, run) || provider.writes != 0 {
				t.Fatal("baseline facts granted execution", actual, err)
			}
		})
	}
}
func TestProtectionAssessmentDoesNotPromoteUnknownOrBypassableSources(t *testing.T) {
	for _, kind := range []string{"hidden_bypass", "pr_only_bypass", "classic_admin_bypass", "unknown_classic_bypass", "missing_pr", "untrusted_app", "loose_checks", "creation_exception", "force_allowed", "stale_policy"} {
		t.Run(kind, func(t *testing.T) {
			state, _, _, provider, _, _, publish := acceptanceFixture(t)
			reader := baselineReader(provider.observation.Repository, "ruleset")
			switch kind {
			case "hidden_bypass":
				reader.detail.BypassActors = nil
			case "pr_only_bypass":
				actor := int64(19)
				reader.detail.BypassActors = []domain.RulesetBypassActor{{ActorType: "Integration", ActorID: &actor, BypassMode: "pull_request"}}
			case "classic_admin_bypass", "unknown_classic_bypass", "force_allowed":
				reader = baselineReader(provider.observation.Repository, "classic")
				if kind == "classic_admin_bypass" {
					disabled := false
					reader.classic.EnforceAdmins = &disabled
				}
				if kind == "unknown_classic_bypass" {
					reader.classic.Reviews.Bypass.Apps = nil
				}
				if kind == "force_allowed" {
					enabled := true
					reader.classic.AllowForcePushes = &enabled
				}
			case "missing_pr":
				reader.detail.Rules = append(reader.detail.Rules[:1], reader.detail.Rules[2:]...)
				syncBaselineRules(reader)
			case "untrusted_app":
				reader.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"harness/acceptance","integration_id":20}]}`)
				syncBaselineRules(reader)
			case "loose_checks":
				reader.detail.Rules[0].Parameters = []byte(`{"strict_required_status_checks_policy":false,"required_status_checks":[{"context":"harness/acceptance","integration_id":19}]}`)
				syncBaselineRules(reader)
			case "creation_exception":
				reader.detail.Rules[0].Parameters = []byte(`{"do_not_enforce_on_create":true,"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"harness/acceptance","integration_id":19}]}`)
				syncBaselineRules(reader)
			}
			svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
			if kind == "stale_policy" {
				reader.beforeDetail = func() {
					reader.beforeDetail = nil
					policy, err := svc.ReadIntegrationPolicy(t.Context(), "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
					if err != nil {
						t.Fatal(err)
					}
					cmd := policy.Command
					cmd.CommandID = "changed"
					cmd.ExpectedRevision = policy.Revision
					cmd.Definition.MergeStrategy = "squash"
					if _, err := svc.SetIntegrationPolicy(t.Context(), "owner", cmd); err != nil {
						t.Fatal(err)
					}
				}
			}
			receipt, err := svc.ObserveIntegrationProtection(t.Context(), "owner", domain.ProtectionObserveCommand{CommandID: "unconfirmed", ProjectID: "p", RemoteID: "origin", PolicyRevision: publish.PolicyRevision, PolicyHash: publish.PolicyHash, Reason: "observe uncertain structure"})
			if err != nil || receipt.BaselineAssessment == nil || receipt.BaselineAssessment.Status != "unconfirmed" || len(receipt.BaselineAssessment.Failures) == 0 {
				t.Fatal(receipt, err)
			}
			if !receipt.SourcesConsistent {
				t.Fatal("structure failure should not erase consistent source facts", receipt)
			}
		})
	}
}
func TestProtectionAssessmentPreservesLightweightDeclaredMode(t *testing.T) {
	state, _, _, provider, _, _, _ := acceptanceFixture(t)
	reader := protectionReaderFixture(provider.observation.Repository) // intentionally incomplete
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithProtectionReader(reader))
	for _, mode := range []string{"off", "manual"} {
		prior, err := svc.ReadIntegrationPolicy(t.Context(), "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
		if err != nil {
			t.Fatal(err)
		}
		c := prior.Command
		c.CommandID = mode
		c.ExpectedRevision = prior.Revision
		c.Definition.RequestedBaselineMode = mode
		c.Definition.AcceptanceCheck = nil
		c.Definition.RequiredChecks = nil
		policy, err := svc.SetIntegrationPolicy(t.Context(), "owner", c)
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := svc.ObserveIntegrationProtection(context.Background(), "owner", domain.ProtectionObserveCommand{CommandID: mode, ProjectID: "p", RemoteID: "origin", PolicyRevision: policy.Revision, PolicyHash: policy.Hash, Reason: "explicit facts only"})
		if err != nil || receipt.BaselineAssessment == nil || receipt.BaselineAssessment.Status != "not_requested" || receipt.BaselineAssessment.RequestedMode != mode || receipt.RequiredChecks == nil || receipt.RequiredChecks.Status != "not_requested" || len(receipt.RequiredChecks.Requirements) != 0 {
			t.Fatal(receipt, err)
		}
	}
}
