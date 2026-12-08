package workflow_test

import (
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/google/jsonschema-go/jsonschema"
	"testing"
)

func TestPublishedPlanningSchemasAcceptCoreScenarioAndRejectInventedAuthority(t *testing.T) {
	blueprint, boundary := developmentBlueprint()
	frame := domain.Frame{SchemaVersion: "frame-v1", RunID: boundary.RunID, PlanRevision: boundary.PlanRevision, Goals: []string{"implement bounded behavior"}, AcceptanceCriteria: []string{"provided input produces expected output"}, Constraints: []string{}, UnresolvedDecisions: []string{}}
	for name, body := range map[string]any{"frame-v1": frame, "blueprint-v1": blueprint} {
		raw, err := domain.PlanningArtifactSchema(name)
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
		encoded, err := domain.EncodeStrict(body)
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(encoded, &value); err != nil {
			t.Fatal(err)
		}
		if err := resolved.Validate(value); err != nil {
			t.Fatal("published schema rejects native scenario", name, err)
		}
		value["approved"] = true
		if err := resolved.Validate(value); err == nil {
			t.Fatal("planner approval accepted by schema", name)
		}
	}
}
