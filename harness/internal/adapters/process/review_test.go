//go:build darwin

package process

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
	"testing"
	"time"
)

func TestReviewNilEnvironmentDoesNotInheritHostSecrets(t *testing.T) {
	t.Setenv("HARNESS_TEST_PRIVATE_VALUE", "must-not-inherit")
	manager, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	output, err := manager.Run(context.Background(), Spec{OperationKey: "env", Executable: "/usr/bin/env", CWD: t.TempDir(), Timeout: time.Second, MaxOutputBytes: 65536})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(output.Stdout), "HARNESS_TEST_PRIVATE_VALUE") {
		t.Fatal("parent environment leaked")
	}
}

func TestReviewReopenedManagerRecoversOnlyMatchingPartialIdentity(t *testing.T) {
	root := t.TempDir()
	manager, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	manager.persistRecord = func(r record) error {
		if r.State != "prepared" && r.State != "starting" {
			return errors.New("injected post-spawn storage outage")
		}
		return manager.writeRecord(r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started, err := manager.Start(ctx, Spec{OperationKey: "restart-gap", Executable: "/bin/sleep", Args: []string{"30"}, CWD: t.TempDir(), Timeout: time.Minute, MaxOutputBytes: 64})
	if err == nil || started.Handle.StartIdentity == "" {
		t.Fatalf("fixture: %+v %v", started, err)
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		manager.Stop(stop, started.Handle, 10*time.Millisecond)
		manager.Collect(stop, started.Handle)
	}()
	reopened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	disk, err := reopened.Lookup(ctx, "restart-gap")
	if err != nil || disk.PID != 0 {
		t.Fatalf("not a real disk gap: %+v %v", disk, err)
	}
	wrong := started.Handle
	wrong.StartIdentity = "other-birth"
	if _, err := reopened.RecoverIdentity(ctx, "restart-gap", wrong); err == nil {
		t.Fatal("foreign birth adopted")
	}
	h, err := reopened.RecoverIdentity(ctx, "restart-gap", started.Handle)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.SealInterrupted(ctx, "restart-gap", h); err == nil {
		t.Fatal("sealed live process")
	}
	observed, err := reopened.Stop(ctx, h, 10*time.Millisecond)
	if err != nil || observed.State != "exited" {
		t.Fatalf("reopened manager left process alive: %+v %v", observed, err)
	}
	if _, err := reopened.Collect(ctx, h); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatalf("unflushed output invented after restart: %v", err)
	}
	if err := reopened.SealInterrupted(ctx, "restart-gap", h); err != nil {
		t.Fatal(err)
	}
	out, err := reopened.Collect(ctx, h)
	if err != nil || out.ExitKnown || !out.Truncated {
		t.Fatal("lost writer incorrectly confirmed", out, err)
	}
	if _, err := reopened.RecoverIdentity(ctx, "another-operation", h); err == nil {
		t.Fatal("hint borrowed by another operation")
	}
}
func TestReviewSpawnMarkerFailureStillStopsOwnedExecution(t *testing.T) {
	manager, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	defer func() {
		manager.mu.Lock()
		pending := make([]*liveProcess, 0, len(manager.live))
		for _, p := range manager.live {
			pending = append(pending, p)
		}
		manager.mu.Unlock()
		for _, p := range pending {
			p.mu.Lock()
			h := p.record.Handle
			p.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			manager.Stop(ctx, h, 10*time.Millisecond)
			cancel()
		}
	}()
	realWrite := manager.persistRecord
	manager.persistRecord = func(r record) error {
		if r.State == "running" {
			return errors.New("injected marker write failure")
		}
		return realWrite(r)
	}
	output, err := manager.Run(context.Background(), Spec{OperationKey: "spawn-gap", Executable: "/bin/sleep", Args: []string{"30"}, CWD: t.TempDir(), Timeout: time.Minute, MaxOutputBytes: 64})
	if err == nil {
		t.Fatal("marker failure concealed")
	}
	var executionErr *ExecutionError
	if !errors.As(err, &executionErr) || executionErr.Handle.PID == 0 {
		t.Fatalf("lost partial execution identity: %v", err)
	}
	if !output.ExitKnown {
		t.Fatal("spawn failure returned before collection")
	}
	observed, err := manager.Observe(context.Background(), executionErr.Handle)
	if err != nil || observed.State != "exited" {
		t.Fatalf("spawn failure left writer alive: %+v %v", observed, err)
	}
}
