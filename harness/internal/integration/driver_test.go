package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"testing"
	"time"
)

type lifecycleExecutor struct {
	starts, stops, collects int
	collectErr              error
	observation             domain.Observation
	ref                     domain.ArtifactRef
	onStart                 func()
	collectedIdentity       domain.ExecutionIdentity
}

func (e *lifecycleExecutor) DescribeRuntime(r domain.StartRequest) (domain.RuntimeSpec, error) {
	return domain.RuntimeSpec{AttemptID: r.AttemptID, Adapter: "fake", OperationKey: r.OperationKey, Path: "/fixture/runtime/" + string(r.AttemptID)}, nil
}

func (e *lifecycleExecutor) Start(context.Context, domain.StartRequest) (domain.StartObservation, error) {
	e.starts++
	if e.onStart != nil {
		e.onStart()
	}
	return domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: "owned"}}, nil
}
func (e *lifecycleExecutor) Observe(context.Context, domain.ExecutionIdentity) (domain.Observation, error) {
	return e.observation, nil
}
func (e *lifecycleExecutor) Stop(context.Context, domain.ExecutionIdentity, string) (domain.Observation, error) {
	e.stops++
	e.observation = domain.Observation{State: "exited"}
	return e.observation, nil
}
func (e *lifecycleExecutor) Collect(_ context.Context, id domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	e.collectedIdentity = id
	e.collects++
	if e.collectErr != nil {
		return domain.ExecutionCollection{}, e.collectErr
	}
	return domain.ExecutionCollection{Output: e.ref, CleanupComplete: true}, nil
}

// T03/T05: cancellation after durable start authority still stops and collects the real execution.
func TestDriverCancelRacingStartDoesNotLoseCleanup(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	executor := &lifecycleExecutor{ref: evidence(t, fs, "cancelled process output"), observation: domain.Observation{State: "running"}}
	executor.onStart = func() {
		if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
			t.Fatal(err)
		}
	}
	driver := kernel.NewExecutionDriver(svc, executor)
	seedOwnedResource(t, store, run)
	effects, _ := store.PendingEffects(ctx, 10)
	if err := driver.StartEffect(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := driver.ReconcileRun(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	if executor.starts != 1 || executor.stops != 1 || executor.collects != 1 {
		t.Fatalf("lifecycle counts: %+v", executor)
	}
	done, err := svc.FinishRun(ctx, run.ID)
	if err != nil || done.Status != domain.RunCancelled {
		t.Fatalf("cancel not finalized: %+v %v", done, err)
	}
}

// T03: daemon restart observes uncertain spawn; it must never call Start again.
func TestDriverRestartObservesSpawnGapInsteadOfStartingAgain(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	claim, err := svc.Claim(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	seedOwnedResource(t, store, run)
	effects, _ := store.PendingEffects(ctx, 10)
	if _, err := svc.BeginStart(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	executor := &lifecycleExecutor{ref: evidence(t, fs, "recovered output"), observation: domain.Observation{State: "unknown"}}
	restarted := testService(store, kernel.WithEvidence(fs))
	driver := kernel.NewExecutionDriver(restarted, executor)
	if err := driver.ReconcileRun(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	waiting, _ := store.ReadRun(ctx, run.ID)
	if waiting.WaitReason != "process_unknown" || executor.starts != 0 {
		t.Fatalf("unknown spawn restarted: %+v %+v", waiting, executor)
	}
	executor.observation = domain.Observation{State: "exited"}
	if err := driver.ReconcileRun(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	attempts, _ := store.Attempts(ctx, run.ID)
	if len(attempts) != 1 || attempts[0].ID != claim.Attempt.ID || attempts[0].Status != domain.AttemptExited {
		t.Fatalf("recovery replaced attempt: %+v", attempts)
	}
	budget, _ := store.ReadBudget(ctx, run.ID)
	if budget.Reserved != 1 {
		t.Fatal("unobserved usage invented")
	}
	if executor.starts != 0 || executor.collects != 1 {
		t.Fatalf("recovery lifecycle: %+v", executor)
	}
}

func TestDriverCancelsUnstartedAllocationWithoutSpendingCall(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	executor := &lifecycleExecutor{ref: evidence(t, fs, "never started")}
	driver := kernel.NewExecutionDriver(svc, executor)
	if err := driver.ReconcileRun(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	budget, _ := store.ReadBudget(ctx, run.ID)
	if budget.Reserved != 0 || budget.Spent != 0 || executor.starts != 0 || executor.stops != 0 {
		t.Fatalf("unstarted cancellation: %+v %+v", budget, executor)
	}
	if !executor.collectedIdentity.NotStartedConfirmed {
		t.Fatal("kernel lost positive non-execution proof")
	}
	if _, err := svc.FinishRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
}

func TestManagementRetriesRemainBoundedAcrossServiceRestart(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	now := time.Now()
	clock := func() time.Time { return now }
	svc := testService(store, kernel.WithEvidence(fs), kernel.WithClock(clock))
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	executor := &lifecycleExecutor{collectErr: errors.New("injected collection failure"), observation: domain.Observation{State: "exited"}}
	driver := kernel.NewExecutionDriver(svc, executor)
	seedOwnedResource(t, store, run)
	effects, _ := store.PendingEffects(ctx, 10)
	if err := driver.StartEffect(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := driver.ReconcileRun(ctx, run.ID, false); err == nil {
			t.Fatal("collection failure hidden")
		}
		now = now.Add(2 * time.Second)
		svc = testService(store, kernel.WithEvidence(fs), kernel.WithClock(clock))
		driver = kernel.NewExecutionDriver(svc, executor)
	}
	if executor.collects != 2 {
		t.Fatalf("unbounded/forgotten retry allowance: %d", executor.collects)
	}
	waiting, _ := store.ReadRun(ctx, run.ID)
	if waiting.Status != domain.RunWaiting || waiting.WaitReason != "evidence_unavailable" {
		t.Fatalf("retry exhausted without retained blocker: %+v", waiting)
	}
}

// A timed-out adapter must not consume the context used to persist its failure.
type timeoutCollection struct {
	lifecycleExecutor
	calls int
}

func (e *timeoutCollection) Collect(ctx context.Context, id domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	e.calls++
	if e.calls == 1 {
		<-ctx.Done()
		return domain.ExecutionCollection{}, ctx.Err()
	}
	return e.lifecycleExecutor.Collect(ctx, id)
}
func TestReviewManagementTimeoutPersistsAndAllowsRemainingRetry(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	now := time.Now()
	svc := testService(store, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }))
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	executor := &timeoutCollection{lifecycleExecutor: lifecycleExecutor{ref: evidence(t, fs, "recovered output"), observation: domain.Observation{State: "exited"}}}
	driver := kernel.NewExecutionDriver(svc, executor)
	seedOwnedResource(t, store, run)
	effects, _ := store.PendingEffects(ctx, 10)
	if err := driver.StartEffect(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := driver.ReconcileRun(ctx, run.ID, false); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("missing timeout: %v", err)
	}
	waiting, _ := store.ReadRun(ctx, run.ID)
	if waiting.WaitReason != "evidence_unavailable" {
		t.Fatalf("lost timeout blocker: %+v", waiting)
	}
	now = now.Add(2 * time.Second)
	if err := driver.ReconcileRun(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	attempts, _ := store.Attempts(ctx, run.ID)
	if executor.calls != 2 || attempts[0].Status != domain.AttemptExited {
		t.Fatalf("retry stuck: %d %+v", executor.calls, attempts)
	}
}

// Daemon shutdown is lifecycle management, not a user's cancellation or retry.
func TestDrainStopsAndCollectsWithoutCancellingOrRespawningRun(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	claim, err := svc.Claim(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	seedOwnedResource(t, store, run)
	executor := &lifecycleExecutor{ref: evidence(t, fs, "shutdown output"), observation: domain.Observation{State: "running"}}
	driver := kernel.NewExecutionDriver(svc, executor)
	effects, _ := store.PendingEffects(ctx, 10)
	if err := driver.StartEffect(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	drain, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := driver.DrainRun(drain, run.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := store.ReadRun(ctx, run.ID)
	attempts, _ := store.Attempts(ctx, run.ID)
	if after.CancelRequested || after.Status.Terminal() || len(attempts) != 1 || attempts[0].ID != claim.Attempt.ID || attempts[0].Status != domain.AttemptExited || !attempts[0].CleanupComplete || executor.starts != 1 || executor.stops != 1 || executor.collects != 1 {
		t.Fatalf("drain changed intent/lost evidence: %+v %+v %+v", after, attempts, executor)
	}
	if err := driver.DrainRun(drain, run.ID); err != nil {
		t.Fatal(err)
	}
	if executor.starts != 1 || executor.stops != 1 || executor.collects != 1 {
		t.Fatal("duplicate lifecycle effects")
	}
}

type deadlineExecutor struct{ *lifecycleExecutor }

func (e deadlineExecutor) Stop(ctx context.Context, _ domain.ExecutionIdentity, _ string) (domain.Observation, error) {
	<-ctx.Done()
	return domain.Observation{State: "unknown"}, ctx.Err()
}
func TestDrainDeadlineRetainsUnconfirmedAttemptForRestart(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
	ids, _ := store.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	seedOwnedResource(t, store, run)
	executor := deadlineExecutor{&lifecycleExecutor{ref: evidence(t, fs, "unconfirmed"), observation: domain.Observation{State: "running"}}}
	driver := kernel.NewExecutionDriver(svc, executor)
	effects, _ := store.PendingEffects(ctx, 10)
	if err := driver.StartEffect(ctx, effects[0].ID); err != nil {
		t.Fatal(err)
	}
	drain, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := driver.DrainRun(drain, run.ID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("recording extended the daemon deadline")
	}
	after, _ := store.ReadRun(ctx, run.ID)
	attempts, _ := store.Attempts(ctx, run.ID)
	if after.CancelRequested || attempts[0].Status == domain.AttemptExited || attempts[0].CleanupComplete || executor.collects != 0 {
		t.Fatal("unknown execution treated as confirmed exit", after, attempts)
	}
	// Recovery still sees the same execution and can finish management without respawn.
	fresh := kernel.NewExecutionDriver(svc, executor.lifecycleExecutor)
	if err := fresh.ReconcileRun(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	attempts, _ = store.Attempts(ctx, run.ID)
	if attempts[0].Status != domain.AttemptExited || executor.starts != 1 {
		t.Fatal("restart lost original attempt", attempts)
	}
}
