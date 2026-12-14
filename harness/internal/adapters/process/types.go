package process

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"time"
)

type Spec struct {
	ObserveStdout                 func([]byte)
	OperationKey, Executable, CWD string
	Args, Env                     []string
	Stdin                         []byte
	Timeout                       time.Duration
	MaxOutputBytes                int64
}
type Handle struct {
	ID            string `json:"id"`
	PID           int    `json:"pid"`
	GroupID       int    `json:"group_id"`
	StartIdentity string `json:"start_identity"`
}
type StartResult struct {
	Outcome string
	Handle  Handle
}
type Observation struct {
	State               string
	NotStartedConfirmed bool
	ExitKnown           bool
	ExitCode            int
	TimedOut            bool
}
type Output struct {
	ElapsedMillis  domain.KnownInt64
	Stdout, Stderr []byte
	Truncated      bool
	ExitKnown      bool
	ExitCode       int
	TimedOut       bool
}

// ExecutionError preserves the partial execution identity even if persistence failed.
type ExecutionError struct {
	Handle Handle
	Cause  error
}

func (e *ExecutionError) Error() string { return "process execution incomplete: " + e.Cause.Error() }
func (e *ExecutionError) Unwrap() error { return e.Cause }

// PartialExecutionHandle exposes recovery identity without coupling the kernel to
// an OS adapter. The operation key separately identifies the persistent marker.
func (e *ExecutionError) PartialExecutionHandle() domain.ExecutionHandle {
	return domain.ExecutionHandle{Adapter: "process", StartIdentity: e.Handle.StartIdentity, PID: e.Handle.PID, GroupID: e.Handle.GroupID}
}
