package planning_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"testing"
)

func TestExplicitQuickRoutingPreservesGradeAndRejectsUnreviewedOrProtectedScope(t *testing.T) {
	_, store, run, cap, _ := fixture(t)
	raw, err := store.Read(context.Background(), run.TrustSources[0].Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var settings domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &settings); err != nil {
		t.Fatal(err)
	}
	w := &settings.Workflows[0]
	w.Name = "quick-code"
	w.BudgetCalls = 4
	w.GateReserve = 2
	w.Roles[0].Mode = "work"
	for _, role := range []string{"a", "b"} {
		p := w.Roles[0]
		p.Role = role
		p.Mode = "evaluate"
		p.ReportSchema = "evaluation-v2"
		w.Roles = append(w.Roles, p)
	}
	w.Steps[0].Mutable = true
	w.Steps[0].RequiredRoles = []string{"a", "b"}
	w.Steps[0].Checks = []domain.CheckSpec{{ID: "test", Version: "1", Command: "test", Required: true, TimeoutMillis: 1000, DefinitionHash: "approved"}}
	run.TrustSources[0].Snapshot = save(t, store, settings)
	run.Request.Goal = domain.GoalValidated
	run.Request.Routing = &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"main.go"}, RiskFlags: []string{}}}
	run.InputHash = run.Request.Hash()
	cap.ReportSchemas = append(cap.ReportSchemas, "evaluation-v2")
	compiler := planning.New(store, []domain.ExecutorCapability{cap})
	router, err := planning.NewRouter(compiler, "standard", planning.WithQuickWorkflows(), planning.WithProtectedPaths(map[string][]string{"p": {"security/"}}))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := router.ProposePlan(context.Background(), run, "run:run", domain.SourceBinding{})
	if err != nil || plan.Workflow != "quick-code" || len(plan.Steps[0].RequiredRoles) != 2 {
		t.Fatal(plan, err)
	}

	synced := run
	synced.Request.Goal = domain.GoalSynced
	synced.InputHash = synced.Request.Hash()
	if router.Supports(synced) {
		t.Fatal("sync admitted without assembled capability")
	}
	syncRouter, err := planning.NewRouter(compiler, "standard", planning.WithQuickWorkflows(), planning.WithSyncedGoal())
	if err != nil {
		t.Fatal(err)
	}
	syncPlan, err := syncRouter.ProposePlan(t.Context(), synced, "run:run", domain.SourceBinding{})
	if err != nil || syncPlan.Workflow != plan.Workflow || len(syncPlan.Steps[0].RequiredRoles) != 2 {
		t.Fatal(syncPlan, err)
	}
	for _, goal := range []domain.CompletionGoal{domain.GoalPRReady, domain.GoalMerged} {
		unsupported := synced
		unsupported.Request.Goal = goal
		if syncRouter.Supports(unsupported) {
			t.Fatal("sync capability enabled another goal", goal)
		}
	}
	remoteRouter, err := planning.NewRouter(compiler, "standard", planning.WithQuickWorkflows(), planning.WithRemoteGoals())
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range []domain.CompletionGoal{domain.GoalPRReady, domain.GoalMerged} {
		remote := run
		remote.Request.Goal = goal
		remote.InputHash = remote.Request.Hash()
		p, err := remoteRouter.ProposePlan(t.Context(), remote, "run:run", domain.SourceBinding{})
		if err != nil || p.Workflow != plan.Workflow {
			t.Fatal("assembled remote goal changed local workflow", p, err)
		}
	}
	for _, scenario := range []string{"unknown_risk", "unclear", "protected", "governance", "remote_goal", "missing_grade"} {
		t.Run(scenario, func(t *testing.T) {
			r := run
			hint := *run.Request.Routing
			r.Request.Routing = &hint
			switch scenario {
			case "unknown_risk":
				hint.RiskReviewed = false
			case "unclear":
				hint.Assessment.RequirementsClear = false
			case "protected":
				hint.Assessment.Paths = []string{"security"}
			case "governance":
				hint.Assessment.Paths = []string{"nested/AGENTS.md"}
			case "remote_goal":
				r.Request.Goal = domain.GoalMerged
			case "missing_grade":
				hint.Grade = "deep"
			}
			r.InputHash = r.Request.Hash()
			if _, err := router.ProposePlan(context.Background(), r, "run:run", domain.SourceBinding{}); err == nil {
				t.Fatal("unsupported contract silently relaxed", scenario)
			}
		})
	}
}
