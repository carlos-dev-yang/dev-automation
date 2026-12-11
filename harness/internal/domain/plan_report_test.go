package domain_test

import (
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/google/jsonschema-go/jsonschema"
	"testing"
)

// Regression for the real provider's top-level oneOf rejection. Semantic guards
// remain in ParseWorkerReport and candidate capture, not a generation union.
func TestPortableReportSchemaSeparatesFieldsFromSemanticGuards(t *testing.T) {
	for _, name := range []string{"worker-v2", "plan-v1"} {
		t.Run(name, func(t *testing.T) {
			raw, err := domain.ReportSchema(name)
			if err != nil {
				t.Fatal(err)
			}
			var object map[string]any
			if err := json.Unmarshal(raw, &object); err != nil {
				t.Fatal(err)
			}
			if object["type"] != "object" || object["oneOf"] != nil || object["anyOf"] != nil || object["allOf"] != nil || object["not"] != nil {
				t.Fatal("provider requires a plain root object")
			}
			properties := object["properties"].(map[string]any)
			if len(properties) != 7 || properties["checks"] != nil || properties["risks"] != nil || len(object["required"].([]any)) != len(properties) {
				t.Fatal("expected seven required fields with nullable unused payloads")
			}
			var schema jsonschema.Schema
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			resolved, err := schema.Resolve(nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, intent := range []string{"completed", "needs_decision"} {
				value := map[string]any{"schema_version": "v2", "intent": intent, "summary": "result", "progress_ref": "checkpoint:1", "evidence_refs": []any{}, "decision": nil, "artifact": nil}
				// Questionless decisions are representable, but must fail kernel validation.
				if err := resolved.Validate(value); err != nil {
					t.Fatal(err)
				}
				value["intent"] = "unknown"
				if err := resolved.Validate(value); err == nil {
					t.Fatal("unknown status allowed")
				}
			}
		})
	}
}
