package domain

import "slices"

// ExecutionBinding is immutable input context, not an execution token.
// The kernel separately authorizes the Attempt and rechecks this scope.
type ExecutionBinding struct {
	RunID        RunID       `json:"run_id"`
	StepID       StepID      `json:"step_id"`
	PlanRevision int64       `json:"plan_revision"`
	PlanHash     string      `json:"plan_hash"`
	WorkspaceID  WorkspaceID `json:"workspace_id"`
	Generation   int64       `json:"generation"`
	Role         string      `json:"role"`
	Purpose      string      `json:"purpose"`
	BatchID      string      `json:"batch_id"`
}

func (b ExecutionBinding) ValidFor(c ExecutionContract, role string) bool {
	if b.RunID != c.RunID || b.PlanRevision != c.PlanRevision || b.Role != role || b.StepID == "" || b.PlanHash == "" || b.Generation < 0 || !slices.Contains([]string{"work", "evaluate", "decision_resume", "submission_finalize", "repair"}, b.Purpose) {
		return false
	}
	return (b.Purpose == "evaluate") == (b.BatchID != "")
}

// ReadyInput carries execution limits derived from the same verified role contract.
type ReadyInput struct {
	Manifest      ArtifactRef
	TimeoutMillis int64
}

func (r ReadyInput) Valid() bool {
	return r.Manifest.Valid() && r.TimeoutMillis > 0 && r.TimeoutMillis <= 86400000
}
