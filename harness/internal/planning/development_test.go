package planning_test

import (
	"bytes"
	"context"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func developmentSettings() domain.WorkflowSettings {
	mkrole := func(name, mode, effort string) domain.RolePolicy {
		schema := "worker-v2"
		if mode == "plan" {
			schema = "plan-v1"
		}
		if mode == "evaluate" {
			schema = "evaluation-v2"
		}
		return domain.RolePolicy{Role: name, Mode: mode, Adapter: "local", Model: "small", Effort: effort, SessionPolicy: "fresh", ReportSchema: schema, RequiredSkills: []string{"core"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}
	}
	fast := domain.CheckSpec{ID: "fast", Version: "1", Command: "go", Args: []string{"test", "./..."}, TimeoutMillis: 1000, Required: true, DefinitionHash: "trusted-fast"}
	full := fast
	full.ID = "full"
	full.DefinitionHash = "trusted-full"
	steps := []domain.WorkflowStep{}
	for _, item := range []struct {
		name, role string
		kind       domain.StepKind
	}{{"frame", "planner", domain.StepPlan}, {"blueprint", "planner", domain.StepPlan}, {"gate0", "planner", domain.StepGate}, {"slice", "worker", domain.StepWork}, {"checkpoint", "worker", domain.StepGate}, {"final", "worker", domain.StepGate}} {
		steps = append(steps, domain.WorkflowStep{Name: item.name, Kind: item.kind, Role: item.role, Mutable: item.name == "slice", Requirements: []string{item.name + " contract"}, RequiredRoles: []string{}, Checks: []domain.CheckSpec{}})
	}
	steps[0].Checks = []domain.CheckSpec{domain.FrameCheckSpec()}
	steps[1].Checks = []domain.CheckSpec{domain.BlueprintCheckSpec()}
	steps[2].RequiredRoles = []string{"plan-reviewer"}
	steps[5].RequiredRoles = []string{"a", "b"}
	steps[5].Checks = []domain.CheckSpec{full}
	return domain.WorkflowSettings{Name: "dev-feature", Version: "v2.4", Grade: "standard", BudgetCalls: 12, GateReserve: 2, Roles: []domain.RolePolicy{mkrole("planner", "plan", "high"), mkrole("plan-reviewer", "evaluate", "high"), mkrole("worker", "work", "low"), mkrole("a", "evaluate", "high"), mkrole("b", "evaluate", "high")}, Steps: steps, Development: &domain.DevelopmentSettings{Checks: []domain.CheckSpec{fast, full}, MaxRecoveryAttempts: 2, BlueprintApprovalMode: "within_scope"}}
}

func TestDevelopmentCompilerFreezesPlanningPhaseAndPreservesStagePolicies(t *testing.T) {
	ctx := context.Background()
	_, store, run, capability, _ := fixture(t)
	settings := developmentSettings()
	run.Request.Goal = domain.GoalValidated
	run.Request.Text = "Implement two dependent operations"
	run.InputHash = run.Request.Hash()
	snapshot := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{settings}}
	run.TrustSources[0].Snapshot = save(t, store, snapshot)
	capability.Efforts = []string{"low", "high"}
	capability.ReportSchemas = []string{"worker-v2", "plan-v1", "evaluation-v2"}
	compiler := planning.New(store, []domain.ExecutorCapability{capability}, planning.WithCheckCommands([]string{"go", "harness.frame", "harness.blueprint"}))
	assessment := workflow.Assessment{Intent: "code", RequirementsClear: true, SingleSlice: false, Paths: []string{"a.go", "b.go"}, RiskFlags: []string{}}
	plan, err := compiler.Compile(ctx, run, assessment, "standard", "w")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Workflow != "dev-feature" || plan.Phase != "planning" || len(plan.Steps) != 3 || plan.Steps[2].Kind != domain.StepGate || plan.BlueprintBoundary == nil || !reflect.DeepEqual(plan.BlueprintBoundary.Paths, assessment.Paths) {
		t.Fatal("wrong bootstrap scope", plan)
	}
	for _, step := range plan.Steps {
		if step.Mutable || step.Kind == domain.StepWork {
			t.Fatal("implementation allocated before blueprint acceptance")
		}
	}
	if err := compiler.ValidatePlan(ctx, run, plan); err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "frame", RunID: run.ID, PlanRevision: run.PlanRevision, Spec: plan.Steps[0]}, Role: "planner", Purpose: "work", Generation: 1}
	prepared, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.LoadStored(ctx, store, prepared.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Requested.Mode != "plan" || loaded.Manifest.Requested.Effort != "high" || loaded.Manifest.Requested.ReportSchema != "plan-v1" {
		t.Fatal(loaded.Manifest.Requested)
	}
	if !bytes.Contains(loaded.Prompt, []byte("frame-v1")) || !bytes.Contains(loaded.Prompt, []byte("acceptance_criteria")) || !bytes.Contains(loaded.Prompt, []byte("trusted-full")) {
		t.Fatal("planner lacks output schema or approved check catalog")
	}

	frameBody := save(t, store, map[string]string{"acceptance_criteria": "Frame requires bounded retry"})
	blueprintBody := save(t, store, map[string]string{"slices": "Blueprint proposes retry loop"})
	frameContext := &domain.PlanningContext{Body: frameBody, Candidate: domain.Candidate{StepID: "frame", AttemptID: "frame-attempt", PlanRevision: run.PlanRevision, Generation: 1, Manifest: frameBody, Report: frameBody, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: frameBody.ID, ContentHash: frameBody.Hash}}}}
	target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: blueprintBody.ID, ContentHash: blueprintBody.Hash}}
	scope = domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "gate0", RunID: run.ID, PlanRevision: run.PlanRevision, Ordinal: 2, Spec: plan.Steps[2]}, Role: "plan-reviewer", Purpose: "evaluate", Generation: 1, PlanningContext: frameContext, TargetBody: &blueprintBody, Candidate: &domain.Candidate{StepID: "gate0", PlanRevision: run.PlanRevision, Generation: 1, Target: target, Manifest: blueprintBody, Report: blueprintBody}, Batch: &domain.EvaluationBatch{ID: "gate0-batch", RunID: run.ID, StepID: "gate0", PlanRevision: run.PlanRevision, Generation: 1, ContractHash: plan.ContractHash, Roles: plan.Steps[2].RequiredRoles, Requirements: plan.Steps[2].Requirements, Checks: plan.Steps[2].Checks, Status: "checks", Target: target, PlanningContext: frameContext}}
	prepared, err = compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = contextassembly.LoadStored(ctx, store, prepared.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Requested.Mode != "evaluate" || !loaded.Manifest.PlanningContext.Equal(frameContext) || loaded.Manifest.TargetBody == nil || *loaded.Manifest.TargetBody != blueprintBody {
		t.Fatal(loaded.Manifest)
	}
	for _, body := range []string{"Frame requires bounded retry", "Blueprint proposes retry loop"} {
		if !bytes.Contains(loaded.Prompt, []byte(body)) {
			t.Fatal("Gate 0 input lost public body", body)
		}
	}
	altered := plan
	copyBoundary := *plan.BlueprintBoundary
	copyBoundary.Paths = []string{"outside.go"}
	altered.BlueprintBoundary = &copyBoundary
	if err := compiler.ValidatePlan(ctx, run, altered); err == nil {
		t.Fatal("plan boundary detached from approved snapshot")
	}
	router, err := planning.NewRouter(compiler, "standard", planning.WithQuickWorkflows())
	if err != nil {
		t.Fatal(err)
	}
	run.Request.Routing = &domain.RoutingRequest{Assessment: assessment, RiskReviewed: true}
	if router.Supports(run) {
		t.Fatal("quick-only runtime silently enabled development")
	}
	enabled, err := planning.NewRouter(compiler, "standard", planning.WithDevelopmentWorkflows(), planning.WithProtectedPaths(map[string][]string{run.Request.ProjectID: {"protected"}}))
	if err != nil {
		t.Fatal(err)
	}
	run.InputHash = run.Request.Hash()
	run.Status = domain.RunPlanning
	proposed, err := enabled.ProposePlan(ctx, run, "w", domain.SourceBinding{})
	if err != nil || proposed.Workflow != "dev-feature" || proposed.Phase != "planning" || len(proposed.Steps) != 3 {
		t.Fatal("assembled development not routed", proposed, err)
	}
	for _, scenario := range []string{"unreviewed", "protected", "governance", "remote_goal", "quick_without_assembly"} {
		candidate := run
		hint := *run.Request.Routing
		candidate.Request.Routing = &hint
		switch scenario {
		case "unreviewed":
			hint.RiskReviewed = false
		case "protected":
			hint.Assessment.Paths = []string{"protected/file.go"}
		case "governance":
			hint.Assessment.Paths = []string{"skills/core/SKILL.md"}
		case "remote_goal":
			candidate.Request.Goal = domain.GoalMerged
		case "quick_without_assembly":
			hint.Assessment.SingleSlice = true
		}
		if enabled.Supports(candidate) {
			t.Fatal("development routing expanded authority", scenario)
		}
	}

}
func TestDevelopmentSettingsCannotRemoveMandatoryGates(t *testing.T) {
	for _, mode := range []string{"valid", "owner_review", "missing_final_role", "missing_required_full", "altered_native", "mutable_plan", "implicit_approval", "missing_catalog_check", "duplicate_final_check", "native_in_commit_catalog", "configured_deferred_review"} {
		w := developmentSettings()
		switch mode {
		case "configured_deferred_review":
			w.Steps[3].ReviewDeferred = true
		case "owner_review":
			w.Development.BlueprintApprovalMode = "owner"
			w.Steps[2].RequiredRoles = []string{}
			w.Steps[2].Checks = []domain.CheckSpec{domain.BlueprintCheckSpec()}
		case "missing_final_role":
			w.Steps[5].RequiredRoles = []string{"a"}
		case "missing_required_full":
			w.Steps[5].Checks = nil
		case "altered_native":
			w.Steps[1].Checks[0].DefinitionHash = "planner assertion"
		case "mutable_plan":
			w.Steps[0].Mutable = true
		case "implicit_approval":
			w.Development.BlueprintApprovalMode = ""
		case "duplicate_final_check":
			w.Steps[5].Checks = append(w.Steps[5].Checks, w.Steps[5].Checks[0])
		case "native_in_commit_catalog":
			w.Development.Checks = append(w.Development.Checks, domain.FrameCheckSpec())
		case "missing_catalog_check":
			w.Development.Checks = w.Development.Checks[:1]
		}
		err := workflow.ValidateSettings(w)
		if mode == "valid" || mode == "owner_review" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("development policy weakened", mode)
		}
	}
}
