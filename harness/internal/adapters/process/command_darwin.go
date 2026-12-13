package process

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
)

// CommandRunner materializes bounded synchronous management output before
// retiring its capture directory. AI/check outputs use the separate persisted
// evidence lifecycle. Unknown execution is retained for explicit recovery.
type CommandRunner struct{ manager *Manager }

func NewCommandRunner(manager *Manager) *CommandRunner { return &CommandRunner{manager} }
func (r *CommandRunner) Run(ctx context.Context, spec Spec) (Output, error) {
	output, runErr := r.manager.Run(ctx, spec)
	cleanup, cancel := context.WithTimeout(lifecycle.Detach(ctx), 3*time.Second)
	defer cancel()
	handle, err := r.manager.Lookup(cleanup, spec.OperationKey)
	if err != nil {
		return output, errors.Join(runErr, err)
	}
	if !output.ExitKnown {
		observed, err := r.manager.Observe(cleanup, handle)
		if err != nil {
			return output, errors.Join(runErr, err)
		}
		if !observed.NotStartedConfirmed {
			return output, runErr
		}
	}
	if err := r.manager.RemoveOperation(cleanup, spec.OperationKey, handle); err != nil {
		return output, &ExecutionError{Handle: handle, Cause: errors.Join(runErr, err)}
	}
	return output, runErr
}

// ReconcileCommand retires only the named owned management operation. It never
// starts a process or infers non-execution from a missing marker. Remote effects
// still require independent read-only observation after local quiescence.
func (r *CommandRunner) ReconcileCommand(ctx context.Context, key string) error {
	work, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	handle, err := r.manager.Lookup(work, key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return r.manager.ObserveOperationAbsent(work, key)
		}
		return err
	}
	if _, err := r.manager.Stop(work, handle, 100*time.Millisecond); err != nil {
		return err
	}
	return r.manager.RemoveOperation(work, key, handle)
}

// ConfirmCommandExit only observes the named capture. A missing or ambiguous
// marker cannot prove the original command has finished.
func (m *Manager) ConfirmCommandExit(ctx context.Context, key string) error {
	h, err := m.Lookup(ctx, key)
	if errors.Is(err, os.ErrNotExist) {
		receipt, e := m.readRemoval("retired/" + operationID(key) + ".json")
		if e != nil || !receipt.Removed {
			return domain.ErrConflict
		}
		return m.ObserveOperationRemoved(ctx, key, receipt.Handle)
	}
	if err != nil {
		return err
	}
	if h.ID != operationID(key) {
		return domain.ErrConflict
	}
	observed, err := m.Observe(ctx, h)
	if err != nil {
		return err
	}
	if observed.State != "exited" {
		return domain.ErrConflict
	}
	return m.settleLocal(ctx, h)
}
func (r *CommandRunner) ConfirmCommandExit(ctx context.Context, key string) error {
	return r.manager.ConfirmCommandExit(ctx, key)
}
