package planning_test

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
	"testing"
)

const decision = `<!-- rd-decision {"id":"D-18","version":"1","project":"p","workflow":"inquiry","topic":"source","state":"approved","source":"docs/DECISION_HISTORY.md"} -->
원문 근거를 사용한다. 예외는 일반 문구 변경이다.`

func TestDecisionReuse(t *testing.T) {
	c, store, run, _, _ := fixture(t)
	raw, err := store.Read(t.Context(), run.TrustSources[0].Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var s domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &s); err != nil {
		t.Fatal(err)
	}
	s.DecisionMarkdown = []string{decision, strings.Replace(decision, `"p"`, `"other"`, 1), strings.Replace(decision, "approved", "superseded", 1), strings.Replace(decision, `"state"`, `"until":1,"state"`, 1)}
	run.CreatedAt = 100
	run.TrustSources[0].Snapshot = save(t, store, s)
	a := domain.TaskAssessment{Intent: "inquiry", RequirementsClear: true}
	for _, id := range []domain.RunID{"first", "fresh"} {
		run.ID = id
		plan, err := c.Compile(t.Context(), run, a, "lean", "")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(plan.Steps[0].Requirements, " "); strings.Count(got, "원문 근거") != 1 || !strings.Contains(got, "예외") || !strings.Contains(got, "D-18") {
			t.Fatal(got)
		}
		if err := c.ValidatePlan(t.Context(), run, plan); err != nil {
			t.Fatal(err)
		}
	}
	s.DecisionMarkdown = append(s.DecisionMarkdown, strings.Replace(decision, "D-18", "D-99", 1))
	run.TrustSources[0].Snapshot = save(t, store, s)
	if _, err := c.Compile(t.Context(), run, a, "lean", ""); err == nil || !strings.Contains(err.Error(), "source") {
		t.Fatal("unresolved conflict", err)
	}
}
