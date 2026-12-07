package planning_test

import (
	"context"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func TestInquirySourceIsPinnedInPlanPromptAndManifest(t *testing.T) {
	compiler, store, run, cap, _ := fixture(t)
	ctx := context.Background()
	source := domain.SourceBinding{ProjectID: "p", RepoID: "r", Ref: "refs/heads/main", OID: strings.Repeat("a", 40), ObservedAt: 1700000000000}
	plan, err := compiler.CompileFromSource(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "stable:p", source)
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "answer", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}, Generation: 7, Role: "reader", Purpose: "work", Source: &source}
	ready, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, store, ready.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Source == nil || *loaded.Manifest.Source != source || loaded.Manifest.Binding.Generation != 7 || !strings.Contains(string(loaded.Prompt), source.OID) || !strings.Contains(string(loaded.Prompt), source.Ref) {
		t.Fatal("input lost pinned source")
	}
	// Changing the live source must not silently rewrite an already compiled plan.
	different := source
	different.OID = strings.Repeat("b", 40)
	scope.Source = &different
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("different view used for pinned plan")
	}
	scope.Source = &source
	modified := plan
	modified.Source = &different
	if err := compiler.ValidatePlan(ctx, run, modified); err == nil {
		t.Fatal("plan source replaced after approval")
	}
	foreign := source
	foreign.ProjectID = "other"
	run.Status = domain.RunPlanning
	if _, err := compiler.CompileFromSource(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "stable:p", foreign); err == nil {
		t.Fatal("foreign source accepted")
	}
}
