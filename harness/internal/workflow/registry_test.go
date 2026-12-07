package workflow_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"testing"
)

func TestRoutingUsesRiskAndIntentRatherThanFileCount(t *testing.T) {
	inquiry := workflow.Assessment{Intent: "inquiry", RequirementsClear: true}
	if id, err := workflow.Select(inquiry); err != nil || id != "inquiry" {
		t.Fatalf("inquiry: %s %v", id, err)
	}
	doc := workflow.Assessment{Intent: "document", RequirementsClear: true, SingleSlice: true, NonNormativeConfirmed: true, Paths: []string{"docs/usage.md"}}
	if id, err := workflow.Select(doc); err != nil || id != "quick-document" {
		t.Fatalf("document: %s %v", id, err)
	}
	code := workflow.Assessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"src/parser.go"}}
	if id, err := workflow.Select(code); err != nil || id != "quick-code" {
		t.Fatalf("code: %s %v", id, err)
	}
	for _, unsafe := range []workflow.Assessment{
		{Intent: "document", RequirementsClear: true, SingleSlice: true, Paths: []string{"docs/policy.md"}},
		{Intent: "document", RequirementsClear: true, SingleSlice: true, NonNormativeConfirmed: true, Paths: []string{"skills/core/SKILL.md"}},
		{Intent: "code", RequirementsClear: true, SingleSlice: true, RiskFlags: []string{"external_write"}, Paths: []string{"one.go"}},
		{Intent: "code", SingleSlice: true, Paths: []string{"one.go"}},
		{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"../outside.go"}},
		{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{".GIT"}},
		{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{".Git/config"}},
	} {
		if _, err := workflow.Select(unsafe); !errors.Is(err, domain.ErrUnsupported) {
			t.Fatalf("risk downgraded: %+v %v", unsafe, err)
		}
	}
}
func role(name, mode string) domain.RolePolicy {
	schema := "worker-v2"
	if mode == "evaluate" {
		schema = "evaluation-v2"
	}
	return domain.RolePolicy{Role: name, Mode: mode, Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: schema, RequiredSkills: []string{}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}
}
func TestQuickCodeFloorCannotBeWeakenedByLeanSettings(t *testing.T) {
	settings := domain.WorkflowSettings{Name: "quick-code", Version: "v2.4", Grade: "lean", BudgetCalls: 4, GateReserve: 2,
		Roles: []domain.RolePolicy{role("worker", "work"), role("a", "evaluate"), role("b", "evaluate")},
		Steps: []domain.WorkflowStep{{Name: "change", Kind: domain.StepWork, Role: "worker", Mutable: true, RequiredRoles: []string{"a", "b"}, Requirements: []string{"correct"}, Checks: []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Args: []string{"test", "./..."}, Required: true, TimeoutMillis: 1000, DefinitionHash: "approved-check"}}}}}
	if err := workflow.ValidateSettings(settings); err != nil {
		t.Fatal(err)
	}
	settings.Steps[0].RequiredRoles = []string{"a"}
	if err := workflow.ValidateSettings(settings); err == nil {
		t.Fatal("lean settings removed B")
	}
	settings.Steps[0].RequiredRoles = []string{"a", "b"}
	settings.Steps[0].Checks[0].Required = false
	if err := workflow.ValidateSettings(settings); err == nil {
		t.Fatal("code checks became optional")
	}
	settings.Steps[0].Checks[0].Required = true
	settings.GateReserve = 1
	if err := workflow.ValidateSettings(settings); err == nil {
		t.Fatal("budget did not preserve A/B reserve")
	}
}
