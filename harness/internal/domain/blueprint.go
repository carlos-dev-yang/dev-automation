package domain

// Blueprint is a proposed development plan. Neither decoding it nor validating
// its graph grants execution, approval, or a quality verdict.
type Blueprint struct {
	SchemaVersion          string                 `json:"schema_version"`
	RunID                  RunID                  `json:"run_id"`
	PlanRevision           int64                  `json:"plan_revision"`
	Goals                  []string               `json:"goals"`
	NonGoals               []string               `json:"non_goals"`
	AcceptanceRequirements []BlueprintRequirement `json:"acceptance_requirements"`
	Slices                 []BlueprintSlice       `json:"slices"`
	CheckpointGroups       []BlueprintCheckpoint  `json:"checkpoint_groups"`
	FullChecks             []string               `json:"full_checks"`
	FinalReviewScope       []string               `json:"final_review_scope"`
	UnresolvedDecisions    []string               `json:"unresolved_decisions"`
	RecoveryAttempts       int                    `json:"recovery_attempts"`
}
type BlueprintRequirement struct {
	ID           string `json:"vr_id"`
	Expectation  string `json:"expectation"`
	EvidenceKind string `json:"evidence_kind"`
}
type BlueprintCondition struct {
	VRID        string   `json:"vr_id"`
	Expectation string   `json:"expectation"`
	Checks      []string `json:"checks"`
}
type BlueprintSlice struct {
	ID              string               `json:"id"`
	Goal            string               `json:"one_sentence_goal"`
	Paths           []string             `json:"paths"`
	DependsOn       []string             `json:"depends_on"`
	DoneConditions  []BlueprintCondition `json:"done_conditions"`
	VRIDs           []string             `json:"vr_ids"`
	FastChecks      []string             `json:"fast_checks"`
	CheckpointAfter string               `json:"checkpoint_after,omitempty"`
}
type BlueprintCheckpoint struct {
	ID            string   `json:"id"`
	SliceIDs      []string `json:"slice_ids"`
	Checks        []string `json:"checks"`
	RecoveryScope []string `json:"recovery_scope"`
}
