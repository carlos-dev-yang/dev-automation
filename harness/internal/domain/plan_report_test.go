package domain_test

import (
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/google/jsonschema-go/jsonschema"
	"testing"
)

func TestPlanDeliverySchemaPreservesProposalAndDecisionBoundaries(t *testing.T) {
	raw, err := domain.ReportSchema("plan-v1")
	if err != nil {
		t.Fatal(err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	body := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "proposal", ProgressRef: "plan", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "json", Content: `{"not_approved":true}`}}
	for _, mode := range []string{"proposal", "missing_body", "decision"} {
		current := body
		if mode == "missing_body" {
			current.Artifact = nil
		}
		if mode == "decision" {
			current.Intent = "needs_decision"
			current.Artifact = nil
			current.Decision = &domain.DecisionDetails{Question: "Which scope?", Options: []string{}, Impact: "Changes the plan"}
		}
		encoded, err := domain.EncodeStrict(current)
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(encoded, &value); err != nil {
			t.Fatal(err)
		}
		validation := resolved.Validate(value)
		if mode == "missing_body" {
			if validation == nil {
				t.Fatal("completed plan without body allowed")
			}
			continue
		}
		if validation != nil {
			t.Fatal(validation)
		}
		parsed, err := domain.ParseWorkerReport(encoded)
		if err != nil || parsed.Intent != current.Intent {
			t.Fatal(parsed, err)
		}
	}
}
