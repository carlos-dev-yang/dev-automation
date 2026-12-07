package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type ExecutionHandle struct {
	Adapter       string `json:"adapter"`
	StartIdentity string `json:"start_identity"`
	PID           int    `json:"pid"`
	GroupID       int    `json:"group_id"`
}
type StartObservation struct {
	Outcome string
	Handle  ExecutionHandle
}
type Submission struct {
	Kind        string           `json:"kind"`
	Decision    *DecisionDetails `json:"decision,omitempty"`
	ProgressRef string           `json:"progress_ref"`
	Dirty       bool             `json:"dirty"`
	ReportRef   string           `json:"report_ref"`
	Target      Target           `json:"target"`
}

func (s Submission) Validate() error {
	if s.Kind != "completed" && s.Kind != "needs_decision" {
		return ErrInvalidRequest
	}
	if s.Kind == "needs_decision" && (s.Decision == nil || !s.Decision.Valid() || s.ProgressRef == "") {
		return ErrInvalidRequest
	}
	if s.Kind == "completed" && s.Decision != nil {
		return ErrInvalidRequest
	}
	return nil
}

type SubmitCommand struct {
	CommandID                string
	AttemptID                AttemptID
	Token                    string
	PlanRevision, Generation int64
	Submission               Submission
}

func (c SubmitCommand) Hash() string {
	b, _ := json.Marshal(struct {
		CommandID                string
		AttemptID                AttemptID
		PlanRevision, Generation int64
		Submission               Submission
	}{c.CommandID, c.AttemptID, c.PlanRevision, c.Generation, c.Submission})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type Receipt struct {
	ID          string     `json:"id"`
	RunID       RunID      `json:"run_id"`
	AttemptID   AttemptID  `json:"attempt_id"`
	PayloadHash string     `json:"payload_hash"`
	Submission  Submission `json:"submission"`
}
type CollectedResult struct {
	RawOutputRef       string
	Usage              ExecutionUsage
	TranscriptRef      string
	ObservedSubmission *Submission
	CleanupComplete    bool
	OutputRef          string
	Dirty              bool
	ExitCode           KnownInt64
}
type Decision struct {
	VerificationBatchID string
	ResumePurpose       string
	ID                  string
	RunID               RunID
	StepID              StepID
	AttemptID           AttemptID
	PlanRevision        int64
	Details             DecisionDetails
	ProgressRef         string
	Answer, Status      string
}
