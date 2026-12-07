package integration_test

import (
	"context"
	"errors"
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
