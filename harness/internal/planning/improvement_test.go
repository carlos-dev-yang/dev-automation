package planning_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

func TestImprovementCompilerPreservesApprovalAndRequiresSkillValidation(t *testing.T) {
	ctx := context.Background()
	_, store, run, cap, _ := fixture(t)
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{
		"ops-skill-evolution/SKILL.md": {Data: []byte("---\nname: ops-skill-evolution\ndescription: skill improvement\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nRead SKILL_AUTHORING_GUIDE.md and rewrite the skill coherently.\n")},
	}))
	if err != nil {
		t.Fatal(err)
	}
	run.TrustSources[1].Snapshot, err = catalog.SaveSnapshot(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	worker := domain.RolePolicy{Role: "worker", Mode: "work", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"ops-skill-evolution"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}
	a, b := worker, worker
	a.Role, a.Mode, a.ReportSchema = "a", "evaluate", "evaluation-v2"
	b.Role, b.Mode, b.ReportSchema = "b", "evaluate", "evaluation-v2"
	validation := domain.CheckSpec{ID: "skill-validation", Version: "1", Command: "skills.validate", Args: []string{"validate-skills", "--skills-root", "skills"}, TimeoutMillis: 10000, Required: true, DefinitionHash: "approved-validator-v1"}
	w := domain.WorkflowSettings{Name: "quick-code", Version: "v2.4", Grade: "lean", BudgetCalls: 8, GateReserve: 2, Roles: []domain.RolePolicy{worker, a, b}, Steps: []domain.WorkflowStep{{Name: "amend", Kind: domain.StepWork, Role: "worker", Mutable: true, RequiredRoles: []string{"a", "b"}, Checks: []domain.CheckSpec{validation}, Requirements: []string{"clarify the reviewed failure"}}}}
	run.Request.Goal = domain.GoalValidated
	run.Request.Routing = &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"skills/example/SKILL.md"}, RiskFlags: []string{}}}
	run.Request.Improvement = &domain.ImprovementRequest{ProposalID: "proposal", Reason: "approved bounded candidate"}
	run.Request.BudgetParent = &domain.BudgetParent{RunID: "original", ExpectedVersion: 2, Reason: "original goal budget"}
	run.ParentRunID = "original"
	run.Improvement = &domain.ImprovementAuthorization{Proposal: domain.ImprovementProposal{ID: "proposal", ProjectID: "source-project", Actor: "owner", Status: "proposed", Command: domain.ImprovementProposalCommand{CommandID: "proposal", Kind: "skill", Findings: []domain.FindingVersion{{ID: "finding", Version: 2}}, Paths: []string{"skills/example"}, Hypothesis: "clarify ambiguity", ExpectedBenefit: "less repeated failure", MaxCalls: 4, Reason: "human reviewed cause"}}}
	run.InputHash = run.Request.Hash()
	run.TrustSources[0].Snapshot = save(t, store, domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{w}})
	cap.ReportSchemas = append(cap.ReportSchemas, "evaluation-v2")
	c := planning.New(store, []domain.ExecutorCapability{cap}, planning.WithCheckCommands([]string{"skills.validate"}))
	router, err := planning.NewRouter(c, "lean", planning.WithQuickWorkflows(), planning.WithProtectedPaths(map[string][]string{"p": {"skills/runtime-owned"}}))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := router.ProposePlan(ctx, run, "workspace", domain.SourceBinding{})
	if err != nil || plan.Workflow != "quick-code" || plan.BudgetCalls != 4 || plan.GateReserve != 2 {
		t.Fatal(plan, err)
	}
	if err := c.ValidatePlan(ctx, run, plan); err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "step", RunID: run.ID, PlanRevision: run.PlanRevision, Spec: plan.Steps[0]}, Role: "worker", Purpose: "work", Generation: 1}
	ready, err := c.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, store, ready.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(contract.Improvement, run.Improvement) {
		t.Fatal("approval lost from actual execution contract", err)
	}
	if !strings.Contains(string(loaded.Prompt), "clarify ambiguity") || !strings.Contains(string(loaded.Prompt), "human reviewed cause") {
		t.Fatal("worker did not receive approved proposal")
	}
	run.Status = domain.RunPlanning
	for _, scenario := range []string{"missing_validation", "optional_validation", "different_command", "missing_skill", "changed_assessment", "missing_authorization", "protected_runtime", "control_quick"} {
		t.Run(scenario, func(t *testing.T) {
			r := run
			hint := *run.Request.Routing
			r.Request.Routing = &hint
			settings := w
			settings.Steps = append([]domain.WorkflowStep{}, w.Steps...)
			settings.Steps[0].Checks = append([]domain.CheckSpec{}, w.Steps[0].Checks...)
			settings.Roles = append([]domain.RolePolicy{}, w.Roles...)
			switch scenario {
			case "missing_validation":
				settings.Steps[0].Checks = []domain.CheckSpec{{ID: "other", Version: "1", Command: "skills.validate", Required: true, TimeoutMillis: 1000, DefinitionHash: "other"}}
			case "optional_validation":
				settings.Steps[0].Checks[0].Required = false
			case "different_command":
				settings.Steps[0].Checks[0].Args = []string{"--version"}
			case "missing_skill":
				settings.Roles[0].RequiredSkills = []string{}
			case "changed_assessment":
				hint.Assessment.Paths = []string{"skills/other/SKILL.md"}
			case "missing_authorization":
				r.Improvement = nil
			case "protected_runtime":
				hint.Assessment.Paths = []string{"skills/runtime-owned/SKILL.md"}
				approval := *r.Improvement
				approval.Proposal.Command.Paths = []string{"skills"}
				r.Improvement = &approval
			case "control_quick":
				approval := *r.Improvement
				approval.Proposal.Command.Kind = "control"
				r.Improvement = &approval
			}
			r.TrustSources = append([]domain.TrustSourceRef{}, run.TrustSources...)
			r.TrustSources[0].Snapshot = save(t, store, domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{settings}})
			r.InputHash = r.Request.Hash()
			if _, err := router.ProposePlan(ctx, r, "workspace", domain.SourceBinding{}); err == nil {
				t.Fatal("improvement boundary bypassed")
			}
		})
	}
	// A caller cannot bypass the router by supplying another assessment to the compiler.
	other := run.Request.Routing.Assessment
	other.Paths = []string{"harness/gate.go"}
	if _, err := c.Compile(ctx, run, other, "lean", "workspace"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("compiler replaced approved scope", err)
	}
}
