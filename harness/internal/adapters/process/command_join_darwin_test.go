package process

import (
	"context"
	"testing"
	"time"
)

// A short-lived helper can outlive its leader and hold the capture pipe open.
// The command must join the writer, then independently check the whole group.
func TestManagementJoinsExitingGroupBeforeClose(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	out, err := NewCommandRunner(m).Run(ctx, Spec{OperationKey: "restore:fetch", Executable: "/bin/sh", CWD: t.TempDir(), Args: []string{"-c", "/bin/sleep 0.07 & exit 0"}, Timeout: time.Second, MaxOutputBytes: 1024})
	closeErr := m.Close()
	if err != nil || !out.ExitKnown || out.ExitCode != 0 || closeErr != nil {
		t.Fatal("command and close", err, out.ExitKnown, out.ExitCode, closeErr)
	}
}

func TestManagementNeverAcceptsSurvivingGroup(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	const key = "restore:lingering"
	_, err = NewCommandRunner(m).Run(ctx, Spec{OperationKey: key, Executable: "/bin/sh", CWD: t.TempDir(), Args: []string{"-c", "/bin/sleep 0.8 </dev/null >/dev/null 2>&1 & exit 0"}, Timeout: time.Second, MaxOutputBytes: 1024})
	if err == nil {
		t.Fatal("unsettled group accepted")
	}
	if _, e := m.Lookup(ctx, key); e != nil {
		t.Fatal("capture lost", e)
	}
}

func TestConfirmRestoreExitBindsMarkerToOperation(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx := t.Context()
	const key = "restore:fetch"
	if m.ConfirmCommandExit(ctx, key) == nil {
		t.Fatal("missing capture")
	}
	start, err := m.Start(ctx, Spec{OperationKey: key, Executable: "/bin/sleep", Args: []string{"0.4"}, CWD: t.TempDir(), Timeout: 3 * time.Second, MaxOutputBytes: 64})
	if err != nil {
		t.Fatal(err)
	}
	if m.ConfirmCommandExit(ctx, key) == nil {
		t.Fatal("live fetch")
	}
	if err = m.settleLocal(ctx, start.Handle); err != nil {
		t.Fatal(err)
	}
	// Recreate the last durable marker when the final write did not commit.
	r := record{Handle: start.Handle, State: "running"}
	if err = m.writeRecord(r); err != nil {
		t.Fatal(err)
	}
	if err = m.ConfirmCommandExit(ctx, key); err != nil {
		t.Fatal("exited group not recognized", err)
	}
	const other = "foreign:fetch"
	id := operationID(other)
	if err = m.root.Mkdir(id, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := m.root.ReadFile(start.Handle.ID + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = m.root.WriteFile(id+"/state.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	if m.ConfirmCommandExit(ctx, other) == nil {
		t.Fatal("borrowed another operation's exit")
	}
}
