package domain

type StartRequest struct {
	Runtime                                            *Resource
	Input                                              ArtifactRef
	Binding                                            ExecutionBinding
	Resource                                           *Resource
	Mutable                                            bool
	OperationKey                                       string
	AttemptID                                          AttemptID
	RunID                                              RunID
	Role, Purpose, Token, CWD, InputRef, SessionPolicy string
	Deadline                                           int64
}
type ExecutionIdentity struct {
	NotStartedConfirmed bool
	AttemptID           AttemptID
	OperationKey        string
	Handle              ExecutionHandle
}
type Observation struct {
	NotStartedConfirmed bool
	State               string // running, exited, absent_confirmed, unknown
	Handle              ExecutionHandle
}
type ExecutionCollection struct {
	Usage           ExecutionUsage
	Transcript      ArtifactRef
	Output          ArtifactRef
	CleanupComplete bool
	Dirty           bool
	ExitCode        KnownInt64
}
