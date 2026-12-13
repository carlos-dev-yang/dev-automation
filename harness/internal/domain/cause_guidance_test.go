package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Both reviewers rejected a deleted paragraph but attributed it to design,
// even though the acceptance requirement explicitly preserved all other bytes.
func TestEvaluationCauseBoundary(t *testing.T) {
	raw, err := domain.ReportSchema("evaluation-v2")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Items struct {
				Properties map[string]struct{ Description string }
			}
		}
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	guide := schema.Properties["findings"].Items.Properties["cause"].Description
	for _, term := range []string{"design", "implementation", "evidence", "requirement", "candidate"} {
		if !strings.Contains(guide, term) {
			t.Errorf("cause guidance lacks %q: %s", term, guide)
		}
	}
}
