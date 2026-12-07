package process

import "time"

type Spec struct {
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
	Stdout, Stderr []byte
	Truncated      bool
	ExitKnown      bool
	ExitCode       int
	TimedOut       bool
}
