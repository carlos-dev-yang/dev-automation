package integration_test

import (
	"context"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestStartPersistsRuntimeInventoryBeforeSpawning(t *testing.T) {
	store, svc, run := plannedRun(t)
	seedOwnedResource(t, store, run)
	ctx := context.Background()
	steps, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := svc.Claim(ctx, steps[0])
	if err != nil {
		t.Fatal(err)
	}
	executor := &lifecycleExecutor{}
	executor.onStart = func() {
		resource, err := store.ReadResource(ctx, "execution:"+string(claim.Attempt.ID))
		if err != nil || resource.OwnerRunID != run.ID || resource.Kind != "local_execution" || resource.CleanupPhase != "post_run" || resource.State != "creating" {
			t.Fatalf("spawn has no durable cleanup ownership: %+v %v", resource, err)
		}
	}
	effects, err := store.PendingEffects(ctx, 10)
	if err != nil || len(effects) != 1 {
		t.Fatalf("effects: %+v %v", effects, err)
	}
	if err := kernel.NewExecutionDriver(svc, executor).StartEffect(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	resources, err := store.Resources(ctx, run.ID)
	if err != nil || len(resources) != 2 {
		t.Fatalf("runtime absent from inventory: %+v %v", resources, err)
	}
}
