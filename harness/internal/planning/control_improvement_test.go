package planning_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
)

func TestControlImprovementRetainsDevelopmentPlanningAndIndependentGatePolicies(t *testing.T) {
	ctx := context.Background()
	_, store, run, capability, _ := fixture(t)
	w := developmentSettings()
	run.Request.Goal = domain.GoalValidated
	run.Request.Routing = &domain.RoutingRequest{Grade: "standard", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, Paths: []string{"harness/gate.go"}, RiskFlags: []string{}}}
	run.Request.Improvement = &domain.ImprovementRequest{ProposalID: "control-proposal", Reason: "approve candidate work"}
	run.Request.BudgetParent = &domain.BudgetParent{RunID: "original", ExpectedVersion: 2, Reason: "original cost envelope"}
	run.ParentRunID = "original"
	run.Improvement = &domain.ImprovementAuthorization{Proposal: domain.ImprovementProposal{ID: "control-proposal", ProjectID: "p", Actor: "owner", Status: "proposed", Command: domain.ImprovementProposalCommand{CommandID: "proposal", Kind: "control", Findings: []domain.FindingVersion{{ID: "finding", Version: 2}}, Paths: []string{"harness"}, Hypothesis: "fix the observed gate bug", ExpectedBenefit: "accurate failures", MaxCalls: 10, Reason: "human reviewed process defect"}}}
	run.InputHash = run.Request.Hash()
	run.TrustSources[0].Snapshot = save(t, store, domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{w}})
	capability.Efforts = []string{"low", "high"}
	capability.ReportSchemas = []string{"worker-v2", "plan-v1", "evaluation-v2"}
	c := planning.New(store, []domain.ExecutorCapability{capability}, planning.WithCheckCommands([]string{"go", "harness.frame", "harness.blueprint"}))
	router, err := planning.NewRouter(c, "standard", planning.WithDevelopmentWorkflows())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := router.ProposePlan(ctx, run, "workspace", domain.SourceBinding{})
	if err != nil || plan.Workflow != "dev-feature" || plan.Phase != "planning" || plan.BudgetCalls != 10 || len(plan.Steps) != 3 || !reflect.DeepEqual(plan.BlueprintBoundary.Paths, run.Request.Routing.Assessment.Paths) {
		t.Fatal(plan, err)
	}
	for _, step := range plan.Steps {
		if step.Mutable {
			t.Fatal("control change skipped planning", step)
		}
	}
	if err := c.ValidatePlan(ctx, run, plan); err != nil {
		t.Fatal(err)
	}
	// Approval metadata is frozen independently of the ordinary settings source.
	changed := *run.Improvement
	changed.Proposal.Command.Hypothesis = "replace current evaluator"
	run.Improvement = &changed
	if err := c.ValidatePlan(ctx, run, plan); err == nil {
		t.Fatal("loaded plan accepted a substituted proposal")
	}
}
