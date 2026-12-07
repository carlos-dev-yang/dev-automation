package process

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/ownedfs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// ObserveOperationAbsent distinguishes no capture from a damaged capture whose
// record file alone is missing. It does not authorize a later process start.
func (m *Manager) ObserveOperationAbsent(ctx context.Context, key string) error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed || key == "" || len(key) > 256 {
		return domain.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := m.root.Lstat(operationID(key)); !errors.Is(err, os.ErrNotExist) {
		return domain.ErrConflict
	}
	return nil
}

type removal struct {
	Handle    Handle           `json:"handle"`
	Directory ownedfs.Identity `json:"directory"`
	Removed   bool             `json:"removed"`
}

func (m *Manager) RemoveOperation(ctx context.Context, key string, h Handle) error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed || key == "" || h.ID != operationID(key) {
		return domain.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.root.MkdirAll("retired", 0700); err != nil {
		return err
	}
	name := "retired/" + h.ID + ".json"
	r, err := m.readRemoval(name)
	if errors.Is(err, os.ErrNotExist) {
		if err := m.settleLocal(ctx, h); err != nil {
			return err
		}
		o, err := m.Observe(ctx, h)
		if err != nil {
			return err
		}
		if o.State != "exited" && !o.NotStartedConfirmed {
			return domain.ErrConflict
		}
		if !o.NotStartedConfirmed {
			if _, err := m.Collect(ctx, h); err != nil {
				return err
			}
		}
		identity, err := ownedfs.Inspect(m.root, h.ID)
		if err != nil {
			return err
		}
		r = removal{Handle: h, Directory: identity}
		if err := m.saveRemoval(name, r, true); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if r.Handle != h {
		return domain.ErrConflict
	}
	if r.Removed {
		if _, err := m.root.Lstat(h.ID); !errors.Is(err, os.ErrNotExist) {
			return domain.ErrConflict
		}
		return nil
	}
	if err := ownedfs.Remove(m.root, h.ID, r.Directory, map[string]bool{"state.json": false, "state.next": false, "stdout": false, "stderr": false}); err != nil {
		return err
	}
	r.Removed = true
	return m.saveRemoval(name, r, false)
}
func (m *Manager) readRemoval(name string) (removal, error) {
	var r removal
	f, err := m.root.Open(name)
	if err != nil {
		return r, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return r, err
	}
	err = domain.DecodeStrict(raw, &r)
	return r, err
}
func (m *Manager) saveRemoval(name string, r removal, create bool) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	return ownedfs.WriteReceipt(m.root, name, raw, create)
}

func (m *Manager) ObserveOperationRemoved(ctx context.Context, key string, h Handle) error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed || key == "" || h.ID != operationID(key) {
		return domain.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r, err := m.readRemoval("retired/" + h.ID + ".json")
	if err != nil {
		return err
	}
	if r.Handle != h {
		return domain.ErrConflict
	}
	if _, err := m.root.Lstat(h.ID); !errors.Is(err, os.ErrNotExist) {
		return domain.ErrConflict
	}
	return nil
}
