//go:build darwin

package daemonlock_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestDaemonOwnershipUsesLiveOSLockNotStalePIDAndNeverUnlinks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "daemon.lock")
	if err := os.WriteFile(path, []byte("old PID is not authority"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := daemonlock.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if second, err := daemonlock.Acquire(root); !errors.Is(err, domain.ErrConflict) {
		if second != nil {
			second.Close()
		}
		t.Fatal("second daemon acquired same runtime", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("lock path was replaced", err)
	}
	restarted, err := daemonlock.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	} // old owner's repeated close cannot release new owner.
	if other, err := daemonlock.Acquire(root); !errors.Is(err, domain.ErrConflict) {
		if other != nil {
			other.Close()
		}
		t.Fatal("old owner released new lock", err)
	}
}
func TestDaemonLockDoesNotFollowSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "keep")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "daemon.lock")); err != nil {
		t.Fatal(err)
	}
	if lock, err := daemonlock.Acquire(root); err == nil {
		lock.Close()
		t.Fatal("followed lock symlink")
	}
	if raw, err := os.ReadFile(outside); err != nil || string(raw) != "keep" {
		t.Fatal("symlink target changed", err)
	}
}
