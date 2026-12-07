package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type runtimeCleaner struct {
	calls, observations int
	failure             error
	removed             bool
}

func (c *runtimeCleaner) RemoveRuntime(_ context.Context, request domain.RuntimeCleanup) error {
	c.calls++
	if request.Resource.State != "retiring" || request.Attempt.Status != domain.AttemptExited || !request.Attempt.CleanupComplete || !request.Input.Valid() || !request.Output.Valid() || !request.Transcript.Valid() {
		return domain.ErrConflict
	}
	if c.failure != nil {
		return c.failure
	}
	c.removed = true
	return nil
}
func (c *runtimeCleaner) ObserveRuntimeRemoved(context.Context, domain.RuntimeCleanup) error {
	c.observations++
	if !c.removed {
		return domain.ErrConflict
	}
	return nil
}

func terminalRuntime(t *testing.T, outcome ...string) (*sqlite.Store, *evidencefs.Store, domain.Run) {
	t.Helper()
	store, _, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	svc := testService(store, kernel.WithEvidence(fs))
	ctx := context.Background()
	steps, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	output := evidence(t, fs, "durable output and transcript")
	startOutcome := "started"
	if len(outcome) > 0 {
		startOutcome = outcome[0]
	}
	a := finishWorkerWithOutcome(t, store, svc, steps[0], false, startOutcome, output)
	err = store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadAttempt(ctx, a.ID)
		if err != nil {
			return err
		}
		current.TranscriptRef = output.ID
		if err := tx.WriteAttempt(ctx, current, domain.AttemptExited); err != nil {
			return err
		}
		effect, err := tx.FindStartEffect(ctx, a.ID)
		if err != nil {
			return err
		}
		return tx.InsertResource(ctx, domain.Resource{ID: "execution:" + string(a.ID), OwnerRunID: run.ID, EffectID: effect.ID, Kind: "local_execution", Ownership: "exclusive", CleanupPhase: "post_run", State: "present", Version: 1, Runtime: &domain.RuntimeSpec{AttemptID: a.ID, Adapter: "fixture", OperationKey: "attempt:" + string(a.ID), Path: "/registered/runtime/" + string(a.ID), OwnerToken: "owned"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	run, err = svc.FinishRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return store, fs, run
}

// T23: bounded cleanup failures survive new driver instances; no new Attempt or terminal change.
func TestFinalizationRetryBudgetAndBackoffPersist(t *testing.T) {
	store, fs, run := terminalRuntime(t)
	now := time.Now()
	svc := testService(store, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }))
	cleaner := &runtimeCleaner{failure: errors.New("temporary IO")}
	ctx := context.Background()
	driver := kernel.NewFinalizationDriver(svc, cleaner)
	if _, err := driver.Advance(ctx, run.ID); err == nil {
		t.Fatal("cleanup failure hidden")
	}
	if cleaner.calls != 1 {
		t.Fatal(cleaner.calls)
	}
	driver = kernel.NewFinalizationDriver(svc, cleaner)
	if _, err := driver.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if cleaner.calls != 1 {
		t.Fatal("backoff ignored")
	}
	now = now.Add(2 * time.Second)
	if _, err := driver.Advance(ctx, run.ID); err == nil {
		t.Fatal("second failure hidden")
	}
	now = now.Add(time.Minute)
	final, err := driver.Advance(ctx, run.ID)
	if err != nil || final.Status != "blocked" || cleaner.calls != 2 {
		t.Fatalf("unbounded retry: %+v %v calls=%d", final, err, cleaner.calls)
	}
	current, err := store.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunCancelled {
		t.Fatalf("cleanup changed terminal: %+v %v", current, err)
	}
	attempts, _ := store.Attempts(ctx, run.ID)
	if len(attempts) != 1 {
		t.Fatal("cleanup invoked AI")
	}
}

type rejectCleanupResult struct {
	ports.StateStore
	reject bool
}

func (s *rejectCleanupResult) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectCleanupTx{StateTx: tx, parent: s}) })
}

type rejectCleanupTx struct {
	ports.StateTx
	parent *rejectCleanupResult
}

func (t rejectCleanupTx) CASResource(ctx context.Context, r domain.Resource, version int64) error {
	if t.parent.reject && r.State == "removed" {
		return errors.New("lost cleanup commit")
	}
	return t.StateTx.CASResource(ctx, r, version)
}

// T24: deletion succeeded but DB commit failed. Recovery observes absence, without deleting again.
func TestFinalizationRecoversRemovalBeforeDatabaseCommit(t *testing.T) {
	store, fs, run := terminalRuntime(t)
	wrapped := &rejectCleanupResult{StateStore: store, reject: true}
	now := time.Now()
	svc := testService(wrapped, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }))
	cleaner := &runtimeCleaner{}
	ctx := context.Background()
	if _, err := kernel.NewFinalizationDriver(svc, cleaner).Advance(ctx, run.ID); err == nil {
		t.Fatal("lost DB commit ignored")
	}
	if cleaner.calls != 1 || !cleaner.removed {
		t.Fatal("fixture did not remove")
	}
	now = now.Add(35 * time.Second)
	stalled, err := kernel.NewFinalizationDriver(svc, cleaner).Advance(ctx, run.ID)
	if err != nil || stalled.Status != "blocked" || stalled.Blocker == "" {
		t.Fatalf("expired unknown cleanup still running: %+v %v", stalled, err)
	}
	now = now.Add(6 * time.Minute)
	stalled, err = kernel.NewFinalizationDriver(svc, cleaner).Advance(ctx, run.ID)
	if err != nil || stalled.Status != "blocked" || cleaner.calls != 1 {
		t.Fatalf("expired cleanup repeated: %+v %v", stalled, err)
	}
	wrapped.reject = false
	driver := kernel.NewFinalizationDriver(testService(wrapped, kernel.WithEvidence(fs)), cleaner)
	if err := driver.Recover(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	final, err := driver.Advance(ctx, run.ID)
	if err != nil || final.Status != "complete" || cleaner.calls != 1 || cleaner.observations != 1 {
		t.Fatalf("recovery repeated deletion: %+v %v %+v", final, err, cleaner)
	}
}
