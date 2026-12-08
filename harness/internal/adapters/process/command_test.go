//go:build darwin

package process_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
)

func TestManagementCommandRetiresCompletedCaptureWithoutHidingFailureOrRespawning(t *testing.T) {
	root := t.TempDir()
	manager, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	runner := process.NewCommandRunner(manager)
	ctx := context.Background()
	spec := process.Spec{OperationKey: "observed-failure", Executable: "/bin/sh", Args: []string{"-c", "printf observed; exit 7"}, CWD: root, Timeout: time.Second, MaxOutputBytes: 1024}
	output, err := runner.Run(ctx, spec)
	if err != nil || !output.ExitKnown || output.ExitCode != 7 || string(output.Stdout) != "observed" {
		t.Fatal(output, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "retired" {
		t.Fatal("capture remains", entries, err)
	}
	if _, err := runner.Run(ctx, spec); err == nil {
		t.Fatal("retired operation respawned")
	}
	spec.OperationKey = "never-started"
	spec.Executable = filepath.Join(root, "missing-executable")
	if _, err := runner.Run(ctx, spec); err == nil {
		t.Fatal("missing executable succeeded")
	}
	entries, err = os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "retired" {
		t.Fatal("known unstarted capture remains", entries, err)
	}
}
func TestManagementCommandPreservesUncertainExistingProcess(t *testing.T) {
	root := t.TempDir()
	manager, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	spec := process.Spec{OperationKey: "existing-owned", Executable: "/bin/sleep", Args: []string{"10"}, CWD: root, Timeout: 10 * time.Second, MaxOutputBytes: 1024}
	started, err := manager.Start(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { manager.Stop(ctx, started.Handle, 10*time.Millisecond); manager.Collect(ctx, started.Handle) }()
	if _, err := process.NewCommandRunner(manager).Run(ctx, spec); err == nil {
		t.Fatal("collision treated as completed")
	}
	if _, err := os.Stat(filepath.Join(root, started.Handle.ID)); err != nil {
		t.Fatal("unknown capture discarded", err)
	}
	observed, err := manager.Observe(ctx, started.Handle)
	if err != nil || observed.State != "running" {
		t.Fatal("unconfirmed collision terminated existing process", observed, err)
	}
	if _, err := manager.Stop(ctx, started.Handle, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := manager.RemoveOperation(ctx, spec.OperationKey, started.Handle); err != nil {
		t.Fatal(err)
	}
}

func TestManagementReconciliationPreservesDamagedCapture(t *testing.T) {
	root := t.TempDir()
	manager, err := process.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx := context.Background()
	spec := process.Spec{OperationKey: "damaged-owned", Executable: filepath.Join(root, "missing"), CWD: root, Timeout: time.Second, MaxOutputBytes: 1024}
	started, err := manager.Start(ctx, spec)
	if err == nil || started.Outcome != "not_started" || started.Handle.ID == "" {
		t.Fatal(started, err)
	}
	path := filepath.Join(root, started.Handle.ID, "state.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("damaged record"), 0600); err != nil {
		t.Fatal(err)
	}
	runner := process.NewCommandRunner(manager)
	if err := runner.ReconcileCommand(ctx, spec.OperationKey); err == nil {
		t.Fatal("damaged record treated as absent")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("unproven capture removed", err)
	}
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := runner.ReconcileCommand(ctx, spec.OperationKey); err != nil {
			t.Fatal("known unstarted/retired operation not reconciled", err)
		}
	}
	if err := manager.ObserveOperationAbsent(ctx, spec.OperationKey); err != nil {
		t.Fatal("known unstarted capture remains", err)
	}
}
