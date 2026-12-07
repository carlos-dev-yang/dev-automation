package workflow_test

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"testing"
)

func TestFrameRequiresBoundIdentityAndResolvedPlanningInputs(t *testing.T) {
	_, boundary := developmentBlueprint()
	frame := domain.Frame{SchemaVersion: "frame-v1", RunID: boundary.RunID, PlanRevision: boundary.PlanRevision, Goals: []string{"Add bounded retry"}, AcceptanceCriteria: []string{"Transient failure retries twice; cancellation starts no new attempt"}, Constraints: []string{"Keep existing durable run identity"}, UnresolvedDecisions: []string{}}
	for _, mode := range []string{"valid", "wrong_run", "no_acceptance", "unresolved", "empty_goal"} {
		current := frame
		switch mode {
		case "wrong_run":
			current.RunID = "foreign"
		case "no_acceptance":
			current.AcceptanceCriteria = nil
		case "unresolved":
			current.UnresolvedDecisions = []string{"Which API?"}
		case "empty_goal":
			current.Goals = []string{" "}
		}
		raw, err := domain.EncodeStrict(current)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := workflow.ParseFrame(raw, boundary)
		if mode == "valid" {
			if err != nil || parsed.AcceptanceCriteria[0] != frame.AcceptanceCriteria[0] {
				t.Fatal(parsed, err)
			}
		} else if err == nil {
			t.Fatal("invalid Frame admitted", mode)
		}
	}
}
