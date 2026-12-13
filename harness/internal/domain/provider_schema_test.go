package domain_test

import (
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
	"testing"
)

// Codex rejected the real evaluation-v2 schema before issuing an evaluation.
// Check nested objects too, including both possible frozen targets.
func TestEvaluationProviderContract(t *testing.T) {
	raw, err := domain.ReportSchema("evaluation-v2")
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err = json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	checkShape(t, "root", root)
}

func checkShape(t *testing.T, path string, s map[string]any) {
	t.Helper()
	if variants, ok := s["anyOf"].([]any); ok {
		for _, v := range variants {
			checkShape(t, path, v.(map[string]any))
		}
		return
	}
	if s["type"] == nil {
		t.Errorf("missing type %s", path)
	}
	if s["type"] == "object" || s["properties"] != nil {
		props, _ := s["properties"].(map[string]any)
		required, _ := s["required"].([]any)
		if len(props) == 0 || s["additionalProperties"] != false {
			t.Errorf("open object %s", path)
		}
		for k, v := range props {
			if !slices.Contains(required, any(k)) {
				t.Errorf("missing required %s.%s", path, k)
			}
			checkShape(t, path+"."+k, v.(map[string]any))
		}
	}
	if item, ok := s["items"].(map[string]any); ok {
		checkShape(t, path+"[]", item)
	}
}
