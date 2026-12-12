package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
	"strings"
	"testing"
)

func TestScopeAdviceRouting(t *testing.T) {
	p, err := domain.ProposeNaturalGoal("Update wording")
	if err != nil {
		t.Fatal(err)
	}
	scope := domain.AssessScope(p.Text, []string{"a.txt", "b.txt"})
	scope.OID = "observed"
	p.Exploration = &scope
	if !scope.ApplyAdvice([]byte(`{"results":["wording"],"dependencies":[],"unknowns":[],"failure_cost":"ordinary","reason":"same wording","design":"lean","verification":"direct"}`)) {
		t.Fatal(scope)
	}
	applyScopeRouting(&p)
	a := p.Routing.Assessment
	if !a.RequirementsClear || !a.SingleSlice || !slices.Equal(a.Paths, scope.Paths) || p.Routing.Grade != "lean" || p.Routing.Scope.Verification != "integration" {
		t.Fatal(p)
	}
	if !p.NeedsConfirmation || p.Routing.RiskReviewed || !strings.Contains(p.Question, "b.txt") {
		t.Fatal("lost approval boundary", p)
	}
}
