package planning_test

import (
	"context"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func TestCompiledModelTimeBudgetUsesApprovedSettings(t *testing.T) {
	compiler, store, run, _, _ := fixture(t)
	ctx := context.Background()
	raw, err := store.Read(ctx, run.TrustSources[0].Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var settings domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &settings); err != nil {
		t.Fatal(err)
	}
	settings.Workflows[0].ModelTimeBudgetMillis = 1500
	run.TrustSources[0].Snapshot = save(t, store, settings)
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ModelTimeBudgetMillis != 1500 || plan.ModelTimeGateReserveMillis != 0 {
		t.Fatal(plan)
	}
	changed := plan
	changed.ModelTimeBudgetMillis++
	if err := compiler.ValidatePlan(ctx, run, changed); err == nil {
		t.Fatal("unapproved time extension")
	}
	withoutTime := func(original domain.Plan) domain.Plan {
		t.Helper()
		raw, err := store.Read(ctx, original.Snapshot)
		if err != nil {
			t.Fatal(err)
		}
		var snapshot map[string]any
		if err := domain.DecodeStrict(raw, &snapshot); err != nil {
			t.Fatal(err)
		}
		delete(snapshot, "model_time_budget_millis")
		delete(snapshot, "model_time_gate_reserve_millis")
		ref := save(t, store, snapshot)
		original.Snapshot = ref
		original.InputRef = ref.ID
		original.ContractHash = ref.ID
		original.ModelTimeBudgetMillis = 0
		original.ModelTimeGateReserveMillis = 0
		return original
	}
	if err := compiler.ValidatePlan(ctx, run, withoutTime(plan)); err == nil {
		t.Fatal("explicit approved time cap disabled")
	}
	settings.Workflows[0].ModelTimeBudgetMillis = 0
	run.TrustSources[0].Snapshot = save(t, store, settings)
	plan, err = compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ModelTimeBudgetMillis != 2000 {
		t.Fatal("missing setting did not derive finite calls x role deadline", plan)
	}
	if err := compiler.ValidatePlan(ctx, run, withoutTime(plan)); err != nil {
		t.Fatal("legacy call/deadline plan rejected", err)
	}
}
