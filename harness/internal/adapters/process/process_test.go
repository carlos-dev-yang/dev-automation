//go:build darwin

package process_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"testing"
	"time"
)

func waitExited(t *testing.T, m *process.Manager, h process.Handle) process.Observation {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		observed, err := m.Observe(ctx, h)
		if err != nil {
			t.Fatal(err)
		}
		if observed.State == "exited" {
			return observed
		}
		select {
		case <-ctx.Done():
			t.Fatalf("process did not exit: %+v", observed)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
func TestProcessCapsOutputAndKeepsExitEvidence(t *testing.T) {
	root := t.TempDir()
	manager, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx := context.Background()
	result, err := manager.Start(ctx, process.Spec{OperationKey: "bounded", Executable: "/bin/sh", Args: []string{"-c", "printf 'abcdefghij'; printf 'error' >&2; exit 7"}, CWD: t.TempDir(), Timeout: time.Second, MaxOutputBytes: 4})
	if err != nil || result.Outcome != "started" {
		t.Fatalf("start: %+v %v", result, err)
	}
	waitExited(t, manager, result.Handle)
	output, err := manager.Collect(ctx, result.Handle)
	if err != nil {
		t.Fatal(err)
	}
	if !output.ExitKnown || output.ExitCode != 7 || !output.Truncated || string(output.Stdout) != "abcd" || string(output.Stderr) != "erro" {
		t.Fatalf("lost exit/truncation: %+v", output)
	}
	if !output.ElapsedMillis.Known || output.ElapsedMillis.Value < 0 {
		t.Fatal("duration missing", output)
	}
	reopened, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err := reopened.Collect(ctx, result.Handle)
	if err != nil || recovered.ElapsedMillis != output.ElapsedMillis {
		t.Fatal("duration lost on reopen", recovered, err)
	}
	if _, err := manager.Start(ctx, process.Spec{OperationKey: "bounded", Executable: "/bin/echo", CWD: t.TempDir(), Timeout: time.Second, MaxOutputBytes: 4}); err == nil {
		t.Fatal("same operation spawned twice")
	}
}
func TestProcessStopOwnsGroupAndRejectsStaleIdentity(t *testing.T) {
	root := t.TempDir()
	manager, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx := context.Background()
	result, err := manager.Start(ctx, process.Spec{OperationKey: "group", Executable: "/bin/sh", Args: []string{"-c", "sleep 30 & wait"}, CWD: t.TempDir(), Timeout: 2 * time.Second, MaxOutputBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		manager.Stop(stopCtx, result.Handle, 50*time.Millisecond)
	}()
	// Reopened observer uses the persisted marker and OS birth identity, not a remembered PID alone.
	reopened, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err := reopened.Lookup(ctx, "group")
	if err != nil || recovered != result.Handle {
		t.Fatalf("lost spawn handle: %+v %v", recovered, err)
	}
	observed, err := reopened.Observe(ctx, recovered)
	if err != nil || observed.State != "running" {
		t.Fatalf("restart observation: %+v %v", observed, err)
	}
	stale := result.Handle
	stale.StartIdentity = "wrong-birth"
	if _, err := reopened.Stop(ctx, stale, 10*time.Millisecond); err == nil {
		t.Fatal("stale identity could signal process")
	}
	stopCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	stopped, err := manager.Stop(stopCtx, result.Handle, 100*time.Millisecond)
	if err != nil || stopped.State != "exited" {
		t.Fatalf("group not stopped: %+v %v", stopped, err)
	}
	waitExited(t, manager, result.Handle)
	// OS quiescence precedes the local Wait/output flush. Drain it before
	// TempDir cleanup so the scenario cannot race the marker writer.
	if _, err := manager.Collect(stopCtx, result.Handle); err != nil {
		t.Fatal(err)
	}
}

func TestProcessDeadlineStopsItsOwnedExecution(t *testing.T) {
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	result, err := manager.Start(context.Background(), process.Spec{OperationKey: "deadline", Executable: "/bin/sleep", Args: []string{"5"}, CWD: t.TempDir(), Timeout: 50 * time.Millisecond, MaxOutputBytes: 32})
	if err != nil {
		t.Fatal(err)
	}
	waitExited(t, manager, result.Handle)
	output, err := manager.Collect(context.Background(), result.Handle)
	if err != nil || !output.TimedOut || !output.ExitKnown {
		t.Fatalf("deadline result: %+v %v", output, err)
	}
}

func TestCommandCancellationStopsAndCollectsBeforeReturning(t *testing.T) {
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = manager.Run(ctx, process.Spec{OperationKey: "cancel-command", Executable: "/bin/sleep", Args: []string{"5"}, CWD: t.TempDir(), Timeout: time.Second, MaxOutputBytes: 32})
	if err == nil {
		t.Fatal("cancelled command reported success")
	}
	handle, err := manager.Lookup(context.Background(), "cancel-command")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := manager.Observe(context.Background(), handle)
	if err != nil || observed.State != "exited" {
		t.Fatalf("cancel returned with live process: %+v %v", observed, err)
	}
	if _, err := manager.Collect(context.Background(), handle); err != nil {
		t.Fatal(err)
	}
}
