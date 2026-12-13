package process

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Lookup recovers a persisted spawn marker. Missing records are not proof of non-execution.
func (m *Manager) Lookup(ctx context.Context, operationKey string) (Handle, error) {
	if err := ctx.Err(); err != nil {
		return Handle{}, err
	}
	if operationKey == "" || len(operationKey) > 256 {
		return Handle{}, domain.ErrInvalidRequest
	}
	r, err := m.diskRecord(operationID(operationKey))
	if err != nil {
		return Handle{}, err
	}
	return r.Handle, nil
}

// Run is for bounded trusted commands, not a workflow or retry loop. A nonzero
// process exit is returned as observed output for the caller to classify.
func (m *Manager) Run(ctx context.Context, spec Spec) (out Output, outErr error) {
	started, err := m.Start(ctx, spec)
	defer func() {
		if outErr != nil && started.Handle.ID != "" {
			outErr = &ExecutionError{Handle: started.Handle, Cause: outErr}
		}
	}()
	if err != nil || started.Outcome != "started" {
		cause := errors.Join(err, domain.ErrConflict)
		if started.Handle.StartIdentity != "" && started.Outcome != "not_started" {
			return m.stopAndCollect(ctx, started.Handle, cause)
		}
		return Output{}, cause
	}
	// A leader can exit just before its last helper. An unknown group is
	// never success or permission to signal. Give the local waiter and the
	// group a short bounded interval to settle before returning conflict.
	var settleBy time.Time
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		observed, err := m.Observe(ctx, started.Handle)
		if err != nil {
			return m.stopAndCollect(ctx, started.Handle, err)
		}
		if observed.State == "exited" {
			return m.Collect(ctx, started.Handle)
		}
		if observed.State != "running" {
			if settleBy.IsZero() {
				settleBy = time.Now().Add(250 * time.Millisecond)
			}
			if time.Now().After(settleBy) {
				return Output{}, domain.ErrConflict
			}
		}
		select {
		case <-ctx.Done():
			return m.stopAndCollect(ctx, started.Handle, ctx.Err())
		case <-ticker.C:
		}
	}
}
func (m *Manager) stopAndCollect(ctx context.Context, handle Handle, cause error) (Output, error) {
	management, cancel := context.WithTimeout(lifecycle.Detach(ctx), 3*time.Second)
	defer cancel()
	if _, err := m.Stop(management, handle, 100*time.Millisecond); err != nil {
		return Output{}, errors.Join(cause, err)
	}
	output, err := m.Collect(management, handle)
	return output, errors.Join(cause, err)
}
