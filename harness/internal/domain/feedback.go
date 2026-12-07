package domain

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// FeedbackBody is an observation, not a verified cause, decision, or approval.
type FeedbackBody struct {
	RunID               RunID    `json:"run_id,omitempty"`
	Category            string   `json:"category"`
	Summary             string   `json:"summary"`
	Details             string   `json:"details"`
	ClaimedEvidenceRefs []string `json:"claimed_evidence_refs"`
}

func (b FeedbackBody) Validate() error {
	if !slices.Contains([]string{"skill", "tool", "model", "process", "harness", "result", "other"}, b.Category) || strings.TrimSpace(b.Summary) == "" || len(b.Summary) > 4096 || len(b.Details) > 49152 || !utf8.ValidString(b.Summary) || !utf8.ValidString(b.Details) || b.ClaimedEvidenceRefs == nil || len(b.ClaimedEvidenceRefs) > 32 {
		return ErrInvalidRequest
	}
	for _, ref := range b.ClaimedEvidenceRefs {
		if ref == "" || len(ref) > 256 || !utf8.ValidString(ref) {
			return ErrInvalidRequest
		}
	}
	return nil
}

type FeedbackRecord struct {
	ID           string       `json:"id"`
	CommandID    string       `json:"command_id"`
	ProjectID    string       `json:"project_id"`
	Owner        string       `json:"owner"`
	SourceKind   string       `json:"source_kind"`
	RunID        RunID        `json:"run_id,omitempty"`
	AttemptID    AttemptID    `json:"attempt_id,omitempty"`
	StepID       StepID       `json:"step_id,omitempty"`
	PlanRevision int64        `json:"plan_revision,omitempty"`
	BatchID      string       `json:"batch_id,omitempty"`
	InputRef     string       `json:"input_ref,omitempty"`
	Status       string       `json:"status"`
	Body         FeedbackBody `json:"body"`
	CreatedAt    int64        `json:"created_at"`
}
