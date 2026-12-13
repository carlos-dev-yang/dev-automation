package domain

// ExecutionTranscript is the executor's collection envelope, distinct from the
// untrusted WorkerReport inside Output. Unknown effective values stay unknown.
type ExecutionTranscript struct {
	CollectedAt     int64          `json:"collected_at,omitempty"`
	PreparedAt      int64          `json:"prepared_at,omitempty"`
	CLI             string         `json:"cli,omitempty"`
	Stdin           ArtifactRef    `json:"stdin,omitzero"`
	Output          ArtifactRef    `json:"output"`
	Usage           ExecutionUsage `json:"usage"`
	SchemaVersion   string         `json:"schema_version"`
	OperationKey    string         `json:"operation_key"`
	Input           ArtifactRef    `json:"input"`
	Requested       RolePolicy     `json:"requested"`
	EffectiveModel  KnownString    `json:"effective_model"`
	EffectiveEffort KnownString    `json:"effective_effort"`
	Stdout          []byte         `json:"stdout"`
	Stderr          []byte         `json:"stderr"`
	ExitKnown       bool           `json:"exit_known"`
	ExitCode        int            `json:"exit_code"`
	Truncated       bool           `json:"truncated"`
	TimedOut        bool           `json:"timed_out"`
}

type ReplayResult struct {
	ExecutionID  string              `json:"execution_id"`
	Observations []ReplayObservation `json:"observations"`
	Comparison   ReplayComparison    `json:"comparison"`
	CreatedAt    int64               `json:"created_at"`
}
