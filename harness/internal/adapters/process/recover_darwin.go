package process

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// RecoverIdentity accepts only a durable kernel-owned hint for the same spawn
// operation. It repairs the narrow starting→PID persistence gap; normal handle
// equality checks remain unchanged. Missing markers never authorize adoption.
func (m *Manager) RecoverIdentity(ctx context.Context, operationKey string, hint Handle) (Handle, error) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed || operationKey == "" || len(operationKey) > 256 || hint.ID != operationID(operationKey) || hint.PID <= 0 || hint.GroupID != hint.PID || hint.StartIdentity == "" {
		return Handle{}, domain.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return Handle{}, err
	}
	if _, err := m.recordFor(hint); err == nil {
		return hint, nil
	}
	r, err := m.diskRecord(hint.ID)
	if err != nil {
		return Handle{}, err
	}
	if r.State != "starting" || r.Handle != (Handle{ID: hint.ID}) {
		return Handle{}, domain.ErrConflict
	}
	current, err := identity(hint.PID)
	if err != nil && !absent(err) {
		return Handle{}, err
	}
	if err == nil && (current.Birth != hint.StartIdentity || current.GroupID != hint.GroupID) {
		return Handle{}, domain.ErrConflict
	}
	if absent(err) {
		members, groupErr := groupMembers(hint.GroupID)
		if groupErr != nil || len(members) != 0 {
			return Handle{}, errors.Join(domain.ErrConflict, groupErr)
		}
	}
	r.Handle = hint
	r.State = "unknown"
	// PID recovery is not exit/flush evidence. Collect remains blocked until
	// the output lifecycle can be established independently.
	r.ExitKnown, r.OutputReady = false, false
	if err := m.persistRecord(r); err != nil {
		return Handle{}, err
	}
	return hint, nil
}
