package planning_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"slices"
	"testing"
)

func TestExplicitQuickRoutingPreservesGradeAndRejectsUnreviewedOrProtectedScope(t *testing.T) {
	router, compiler, run, _, _ := quickRoutingFixture(t)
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

func quickRoutingFixture(t *testing.T) (*planning.Router, *planning.Compiler, domain.Run, *evidencefs.Store, domain.SettingsSnapshot) {
	t.Helper()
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
	return router, compiler, run, store, settings
}

func TestFrozenRiskFloorSurvivesPlanReopen(t *testing.T) {
	router, compiler, run, store, cfg := quickRoutingFixture(t)
	run.Request.Text = "완료 판정 한 줄 수정"
	run.Request.Routing.Assessment.Paths = []string{"src"}
	run.Request.Routing.Scope = &domain.ScopeReview{Paths: []string{"src"}, Cost: "high", Verification: "deep"}
	run.InputHash = run.Request.Hash()
	ctx := t.Context()
	propose := func() (domain.Plan, error) { return router.ProposePlan(ctx, run, "run:run", domain.SourceBinding{}) }
	if _, err := propose(); err == nil {
		t.Fatal("approved counterexamples missing")
	}
	cfg.DecisionMarkdown = []string{`<!-- rd-decision {"id":"api","version":"1","project":"p","workflow":"quick-code","topic":"api","state":"approved","source":"docs/history.md","area":"src/api","require_checks":["api"]} -->
Preserve the API exception.`}
	step := &cfg.Workflows[0].Steps[0]
	for _, id := range []string{"valid-success", "false-success", "unaffected-exception", "api"} {
		check := step.Checks[0]
		check.ID = id
		check.Required = false
		check.DefinitionHash = id
		step.Checks = append(step.Checks, check)
	}
	run.TrustSources[0].Snapshot = save(t, store, cfg)
	plan, err := propose()
	if err != nil {
		t.Fatal(err)
	}
	if err := compiler.ValidatePlan(ctx, run, plan); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(plan.Steps[0].Requirements, domain.FalseSuccess) || len(plan.Steps[0].Checks) != 5 {
		t.Fatal("lost obligations")
	}
	for i, c := range plan.Steps[0].Checks {
		if !c.Required {
			t.Fatal("optional", c.ID)
		}
		plan.Steps[0].Checks[i].Required = false
		if err := compiler.ValidatePlan(ctx, run, plan); err == nil {
			t.Fatal("lowered frozen check", c.ID)
		}
		plan.Steps[0].Checks[i].Required = true
	}
	run.Request.Routing.Assessment.Paths = []string{"src/apis"}
	run.InputHash = run.Request.Hash()
	other, err := propose()
	if err != nil || other.Steps[0].Checks[4].Required {
		t.Fatal("unrelated scope", err)
	}
}
