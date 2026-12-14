package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestEvaluatorCanFlushUsageWithoutRenewingAuthority(t *testing.T) {
	a := domain.Attempt{BatchID: "ab", Purpose: "evaluate", TokenRevoked: true, Deadline: 60000}
	p := managedProof{submit: true, submittedAt: 1000}
	d := NewExecutionDriver(nil, nil)
	if !d.withinUsageWindow(a, p, 7000) {
		t.Fatal("real evaluator needs more than five seconds after submit")
	}
	a.Deadline = 180000
	if !d.withinUsageWindow(a, p, 21000) || !d.withinUsageWindow(a, p, 120999) || d.withinUsageWindow(a, p, 121000) || d.withinUsageWindow(a, managedProof{}, 7000) || d.withinUsageWindow(a, p, 999) {
		t.Fatal("unbounded or missing proof")
	}
	a.Deadline = 7000
	if d.withinUsageWindow(a, p, 2000) || d.withinUsageWindow(a, p, 7000) {
		t.Fatal("attempt deadline extended")
	}
	a.Deadline = 60000
	a.Mutable = true
	if d.withinUsageWindow(a, p, 7000) {
		t.Fatal("writer gained extra time")
	}
	a.Mutable = false
	a.BatchID = ""
	if d.withinUsageWindow(a, p, 7000) || !d.withinUsageWindow(a, p, 2000) {
		t.Fatal("ordinary window changed")
	}
}
