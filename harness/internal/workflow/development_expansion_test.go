package workflow_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func expansionSettings(boundary workflow.BlueprintBoundary) domain.WorkflowSettings {
	planner := role("planner", "work")
	planner.Mode, planner.ReportSchema, planner.Effort = "plan", "plan-v1", "high"
	w := domain.WorkflowSettings{Name: "dev-feature", Version: "v2.4", Grade: "standard", BudgetCalls: 12, GateReserve: 2, Roles: []domain.RolePolicy{planner, role("worker", "work"), role("a", "evaluate"), role("b", "evaluate")}, Development: &domain.DevelopmentSettings{Checks: slices.Clone(boundary.Checks), MaxRecoveryAttempts: boundary.MaxRecoveryAttempts, BlueprintApprovalMode: "within_scope"}}
	for i, name := range []string{"frame", "blueprint", "gate0", "slice", "checkpoint", "final"} {
		kind, worker := domain.StepGate, "worker"
		if i < 2 {
			kind = domain.StepPlan
		}
		if i < 3 {
			worker = "planner"
		}
		if i == 3 {
			kind = domain.StepWork
		}
		w.Steps = append(w.Steps, domain.WorkflowStep{Name: name, Kind: kind, Role: worker, Mutable: i == 3, Requirements: []string{"preserve approved behavior"}, RequiredRoles: []string{}, Checks: []domain.CheckSpec{}})
	}
	w.Steps[0].Checks = []domain.CheckSpec{domain.FrameCheckSpec()}
	w.Steps[1].Checks = []domain.CheckSpec{domain.BlueprintCheckSpec()}
	w.Steps[2].RequiredRoles = []string{"a"}
	w.Steps[5].RequiredRoles = []string{"a", "b"}
	w.Steps[5].Checks = []domain.CheckSpec{boundary.Checks[2]}
	return w
}
func TestDevelopmentExpansionKeepsFastLocalScopeAndRequiredFinalReview(t *testing.T) {
	b, boundary := developmentBlueprint()
	w := expansionSettings(boundary)
	// A review-only slice has no invented test or per-slice A/B.
	b.AcceptanceRequirements[3].EvidenceKind = "review"
	b.Slices[3].FastChecks = []string{}
	b.Slices[3].DoneConditions[0].Checks = []string{}
	// The proposal cannot remove the configured mandatory full check.
	b.FullChecks = []string{"fast"}
	units, err := workflow.ExpandDevelopment(b, boundary, w)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, unit := range units {
		names = append(names, unit.Step.Name)
	}
	if !slices.Equal(names, []string{"slice:a", "slice:b", "checkpoint:area", "slice:c", "slice:d", "final"}) {
		t.Fatal(names)
	}
	for _, i := range []int{0, 1, 3} {
		unit := units[i]
		if unit.Step.ReviewDeferred || len(unit.Step.Checks) != 1 || unit.Step.Checks[0].ID != "fast" || len(unit.Step.RequiredRoles) != 0 || unit.Step.Role != "worker" || !unit.Step.Mutable {
			t.Fatal("slice escalated to full or AI review", unit)
		}
	}
	if !slices.Equal(units[0].Paths, []string{"a.go"}) || !slices.Equal(units[1].Paths, []string{"b.go"}) || !slices.Equal(units[2].Paths, []string{"a.go", "b.go"}) || units[2].CheckpointID != "area" || units[2].Step.Mutable || units[2].Step.Checks[0].ID != "area" {
		t.Fatal("lost local scope", units)
	}
	if !units[4].Step.ReviewDeferred || units[4].SliceID != "d" || len(units[4].Step.Checks) != 0 || len(units[4].Step.RequiredRoles) != 0 {
		t.Fatal("review-only slice forced expensive checks", units[4])
	}
	final := units[5]
	if !reflect.DeepEqual(final.Step.RequiredRoles, []string{"a", "b"}) || len(final.Step.Checks) != 2 || final.Step.Checks[0].ID != "full" || final.Step.Checks[1].ID != "fast" || !slices.Equal(final.Paths, boundary.Paths) {
		t.Fatal("required final contract lost", final)
	}
	for _, vr := range b.FinalReviewScope {
		if !slices.Contains(final.Step.Requirements, vr) {
			t.Fatal("lost final VR", vr)
		}
	}
	if !slices.Contains(final.Step.Requirements, "preserve approved behavior") {
		t.Fatal("template requirement removed")
	}
	slices.Reverse(b.Slices)
	again, err := workflow.ExpandDevelopment(b, boundary, w)
	if err != nil || !reflect.DeepEqual(units, again) {
		t.Fatal("storage order changed execution", again, err)
	}
	w.Development.Checks[0].DefinitionHash = "altered"
	if _, err := workflow.ExpandDevelopment(b, boundary, w); err == nil {
		t.Fatal("different approved check catalogs silently mixed")
	}
}

func TestDevelopmentExpansionRejectsOptionalCompletionEvidence(t *testing.T) {
	for _, index := range []int{0, 1} {
		b, boundary := developmentBlueprint()
		boundary.Checks[index].Required = false
		w := expansionSettings(boundary)
		units, err := workflow.ExpandDevelopment(b, boundary, w)
		if err == nil {
			for _, unit := range units {
				for _, check := range unit.Step.Checks {
					if !check.Required {
						verdict, complete := (domain.EvaluationBatch{Checks: unit.Step.Checks, CheckResults: []domain.CheckResult{{ID: check.ID, Verdict: domain.Fail}}}).CheckOutcome()
						t.Fatalf("optional completion check generated: %s, failed check became %s complete=%v", unit.Step.Name, verdict.Result, complete)
					}
				}
			}
			t.Fatal("optional completion contract generated")
		}
	}
}
