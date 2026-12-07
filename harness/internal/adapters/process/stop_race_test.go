//go:build darwin

package process

import (
	"context"
	"testing"
	"time"
)

func TestStopReobservesNaturalExitBetweenRunningObservationAndSignal(t *testing.T) {
	manager, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started, err := manager.Start(ctx, Spec{OperationKey: "natural-exit", Executable: "/bin/sleep", Args: []string{"1"}, CWD: t.TempDir(), Timeout: 3 * time.Second, MaxOutputBytes: 64})
	if err != nil || started.Outcome != "started" {
		t.Fatal(started, err)
	}
	observed, err := manager.Observe(ctx, started.Handle)
	if err != nil || observed.State != "running" {
		t.Fatal(observed, err)
	}
	// Reap the real child before the signal path's ownership recheck. This
	// deterministically covers the race without guessing a scheduler interleave.
	if err := manager.settleLocal(ctx, started.Handle); err != nil {
		t.Fatal(err)
	}
	stopped, err := manager.stopRunning(ctx, started.Handle, 10*time.Millisecond)
	if err != nil || stopped.State != "exited" {
		t.Fatal("natural exit became unknown stop", stopped, err)
	}
	output, err := manager.Collect(ctx, started.Handle)
	if err != nil || !output.ExitKnown || output.ExitCode != 0 {
		t.Fatal(output, err)
	}
}
