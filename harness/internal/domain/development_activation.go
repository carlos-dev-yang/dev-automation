package domain

import "strings"

// DevelopmentReview is a read-only view of the public plan offered for approval.
// It carries neither evaluator transcripts nor authority to activate the plan.
type DevelopmentReview struct {
	RunID         RunID             `json:"run_id"`
	RunVersion    int64             `json:"run_version"`
	PlanRevision  int64             `json:"plan_revision"`
	ApprovalMode  string            `json:"approval_mode"`
	Source        DevelopmentSource `json:"source"`
	FrameBody     string            `json:"frame_body"`
	BlueprintBody string            `json:"blueprint_body"`
}

type DevelopmentCommand struct {
	CommandID        string `json:"command_id"`
	ExpectedVersion  int64  `json:"expected_version"`
	GateBatchID      string `json:"gate_batch_id"`
	GateBatchVersion int64  `json:"gate_batch_version"`
	Target           Target `json:"target"`
}

func (c DevelopmentCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedVersion <= 0 || c.GateBatchID == "" || c.GateBatchVersion <= 0 || !c.Target.Valid() || c.Target.Kind != TargetArtifact {
		return ErrInvalidRequest
	}
	return nil
}

type DevelopmentActivation struct {
	RunID            RunID              `json:"run_id"`
	Actor            string             `json:"actor"`
	ApprovalMode     string             `json:"approval_mode"`
	Command          DevelopmentCommand `json:"command"`
	Source           DevelopmentSource  `json:"source"`
	PreviousRevision int64              `json:"previous_revision"`
	Revision         int64              `json:"revision"`
	Version          int64              `json:"version"`
	PlanSnapshot     ArtifactRef        `json:"plan_snapshot"`
	CallsBefore      Budget             `json:"calls_before"`
	ModelTimeBefore  Budget             `json:"model_time_before"`
	CreatedAt        int64              `json:"created_at"`
}
