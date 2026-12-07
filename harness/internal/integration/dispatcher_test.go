package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"sync/atomic"
	"testing"
	"time"
)

// Wake is only a hint. A fresh dispatcher must find committed work without it,
// and a blocked driver cannot prevent the service's cancel transaction.
func TestDispatcherFindsDurableWorkAndDrainsWithoutDuplicateRun(t *testing.T) {
	state, svc, run := plannedRun(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan error, 1)
	var calls atomic.Int32
	dispatcher, err := kernel.NewDispatcher(state, kernel.DispatchConfig{PollInterval: 10 * time.Millisecond, Concurrency: 2, PageSize: 1}, func(ctx context.Context, id domain.RunID, recovering bool) (bool, error) {
		if id != run.ID || !recovering {
			return false, errors.New("lost startup recovery")
		}
		if calls.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-release:
			return true, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { finished <- dispatcher.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("durable work required memory wake")
	}
	for range 100 {
		dispatcher.Wake()
	}
	if err := svc.Cancel(context.Background(), run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal("duplicate in-flight Run")
	}
	cancel()
	close(release)
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("dispatcher did not join")
	}
	dispatcher.Wake() // producers may still signal after shutdown; channel is not closed.
	if calls.Load() != 1 {
		t.Fatal("shutdown allocated more work")
	}
}

func TestDispatcherCursorDoesNotLetBlockedRunStarveLaterRuns(t *testing.T) {
	state, svc, first := plannedRun(t)
	second, err := svc.Submit(context.Background(), domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "dispatch-second", ProjectID: "p", RepoID: "r", Text: "another", Goal: domain.GoalAnswer})
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan domain.RunID, 8)
	d, err := kernel.NewDispatcher(state, kernel.DispatchConfig{PollInterval: 10 * time.Millisecond, Concurrency: 1, PageSize: 1}, func(_ context.Context, id domain.RunID, _ bool) (bool, error) {
		seen <- id
		return false, domain.ErrConflict
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	ids := map[domain.RunID]bool{}
	for !ids[first.ID] || !ids[second.ID] {
		select {
		case id := <-seen:
			ids[id] = true
		case <-time.After(3 * time.Second):
			t.Fatal("one blocked Run starved later work")
		}
	}
	cancel()
	<-done
}

func TestDispatcherRejectsUnsupportedStartButStillRecoversAndCancels(t *testing.T) {
	for _, started := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending_start", true: "already_started"}[started], func(t *testing.T) {
			state, _, run := plannedRun(t)
			ctx := context.Background()
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			ready, err := state.FindActionCandidates(ctx, 10)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Claim(ctx, ready[0]); err != nil {
				t.Fatal(err)
			}
			seedOwnedResource(t, state, run)
			executor := &lifecycleExecutor{ref: evidence(t, fs, "retained output"), observation: domain.Observation{State: "running"}}
			execution := kernel.NewExecutionDriver(svc, executor)
			if started {
				effects, err := state.PendingEffects(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}
				if err := execution.StartEffect(ctx, effects[0].ID); err != nil {
					t.Fatal(err)
				}
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: execution})
			if _, err := driver.Advance(ctx, run.ID, true); !errors.Is(err, domain.ErrUnsupported) {
				t.Fatal("unsupported workflow not rejected", err)
			}
			expected := 0
			if started {
				expected = 1
			}
			if executor.starts != expected || executor.stops != expected {
				t.Fatalf("unsupported execution was spawned or recovery omitted: %+v", executor)
			}
			if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
				t.Fatal(err)
			}
			if _, err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal("unsupported cancellation blocked", err)
			}
			current, err := state.ReadRun(ctx, run.ID)
			if err != nil || current.Status != domain.RunCancelled {
				t.Fatalf("cancel: %+v %v", current, err)
			}
		})
	}
}
