package process

import (
	"context"
	"errors"
	"time"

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
