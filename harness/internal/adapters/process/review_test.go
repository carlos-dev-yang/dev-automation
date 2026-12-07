//go:build darwin

package process

import (
	"context"
	"errors"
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
