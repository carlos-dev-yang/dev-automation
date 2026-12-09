package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func plannedRun(t *testing.T) (*sqlite.Store, *kernel.Service, domain.Run) {
	return plannedRunWithChecks(t, nil)
}
func plannedRunWithChecks(t *testing.T, checks []domain.CheckSpec) (*sqlite.Store, *kernel.Service, domain.Run) {
	return plannedRunWithSteps(t, []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}, Checks: checks}})
}
func plannedRunWithSteps(t *testing.T, specs []domain.StepSpec, configure ...func(domain.Run, *domain.Plan)) (*sqlite.Store, *kernel.Service, domain.Run) {
	return plannedRunForGoal(t, domain.GoalValidated, specs, configure...)
}
func plannedRunForGoal(t *testing.T, goal domain.CompletionGoal, specs []domain.StepSpec, configure ...func(domain.Run, *domain.Plan)) (*sqlite.Store, *kernel.Service, domain.Run) {
	return plannedRunForRequest(t, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "one", ProjectID: "p", RepoID: "r", Text: "change", Goal: goal}, specs, configure...)
}
func plannedRunForRequest(t *testing.T, request domain.IntakeRequest, specs []domain.StepSpec, configure ...func(domain.Run, *domain.Plan)) (*sqlite.Store, *kernel.Service, domain.Run) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	registerProject(t, store, "owner", "p", "r")
	svc := testService(store)
	run, err := svc.Submit(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Transact(ctx, func(tx ports.StateTx) error {
		return tx.InsertWorkspace(ctx, domain.Workspace{CreatedForRunID: run.ID, ID: "w", ProjectID: "p", RepoID: "r", Path: filepath.Join(t.TempDir(), "worktree"), Mode: "run_worktree", Lifecycle: "active", Reservation: "free"})
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "sha256:contract", InputRef: "snapshot:approved", BudgetCalls: 5, GateReserve: 2, Steps: specs}
	for _, apply := range configure {
		apply(run, &plan)
	}
	run, err = svc.SetPlan(ctx, run.ID, "owner", run.Version, plan)
	if err != nil {
		t.Fatal(err)
	}
	return store, svc, run
}

// T02/T03: two dispatchers can race but only one persisted authority may start a writer.
func TestClaimAtomicallyOwnsWorkspaceBudgetAndStart(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ready, err := store.FindActionCandidates(ctx, 10)
	if err != nil || len(ready) != 1 {
		t.Fatalf("ready: %v %v", ready, err)
	}
	var wg sync.WaitGroup
	grants := make(chan domain.Claim, 2)
	errs := make(chan error, 2)
	for range 2 {
		wg.Go(func() { grant, err := svc.Claim(ctx, ready[0]); grants <- grant; errs <- err })
	}
	wg.Wait()
	close(grants)
	close(errs)
	successes := 0
	for err := range errs {
		if err == nil {
			successes++
		} else if !errors.Is(err, domain.ErrConflict) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("writers=%d", successes)
	}
	var grant domain.Claim
	for g := range grants {
		if g.Attempt.ID != "" {
			grant = g
		}
	}
	w, err := store.ReadWorkspace(ctx, "w")
	if err != nil {
		t.Fatal(err)
	}
	if w.OwnerRunID != run.ID || w.Generation != grant.Attempt.Generation || w.Reservation != "held" {
		t.Fatalf("claim detached from reservation: %+v", w)
	}
	effects, err := store.PendingEffects(ctx, 10)
	if err != nil || len(effects) != 1 || effects[0].Kind != "start_attempt" {
		t.Fatalf("start intent: %v %v", effects, err)
	}
	attempts, err := store.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 || attempts[0].TokenHash == grant.Token {
		t.Fatalf("attempt/token storage: %v %v", attempts, err)
	}
	budget, err := store.ReadBudget(ctx, run.ID)
	if err != nil || budget.Reserved != 1 {
		t.Fatalf("budget reservation not atomic: %+v %v", budget, err)
	}
}

// T05: cancel closes authority before asynchronous stop, and an unauthorized actor cannot cancel.
func TestCancelIntentPreventsAnotherClaim(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	candidatesBefore, err := store.FindActionCandidates(ctx, 10)
	if err != nil || len(candidatesBefore) != 1 {
		t.Fatal("missing ready step")
	}
	if err := svc.Cancel(ctx, run.ID, "stranger"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	state, err := store.ReadRun(ctx, run.ID)
	if err != nil || state.Status != domain.RunStopping || !state.CancelRequested {
		t.Fatalf("cancel not durable: %+v %v", state, err)
	}
	candidates, err := store.FindActionCandidates(ctx, 10)
	if err != nil || len(candidates) != 0 {
		t.Fatalf("cancelled Run dispatchable: %v %v", candidates, err)
	}
	if _, err := svc.Claim(ctx, candidatesBefore[0]); err == nil {
		t.Fatal("explicit claim bypassed cancel")
	}
}
