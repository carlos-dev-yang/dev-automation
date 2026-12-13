package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type Attachment struct {
	Ref  string `json:"ref"`
	Hash string `json:"hash"`
}
type IntakeRequest struct {
	Chat         *ChatBinding        `json:"chat,omitempty"`
	Replay       *ReplayBinding      `json:"replay,omitempty"`
	Improvement  *ImprovementRequest `json:"improvement,omitempty"`
	BudgetParent *BudgetParent       `json:"budget_parent,omitempty"`
	Routing      *RoutingRequest     `json:"routing,omitempty"`
	Actor        string              `json:"actor"`
	Source       string              `json:"source"`
	ExternalKey  string              `json:"external_key"`
	ProjectID    string              `json:"project_id"`
	RepoID       string              `json:"repo_id"`
	Text         string              `json:"text"`
	Payload      string              `json:"payload"`
	Attachments  []Attachment        `json:"attachments"`
	Goal         CompletionGoal      `json:"goal"`
}

func (r IntakeRequest) Validate() error {
	if r.Replay != nil && (!r.Replay.Valid() || r.BudgetParent == nil || r.Improvement != nil || r.Goal != GoalAnswer) {
		return ErrInvalidRequest
	}
	if r.Improvement != nil && (!r.Improvement.Valid() || r.BudgetParent == nil) {
		return ErrInvalidRequest
	}
	if r.BudgetParent != nil && !r.BudgetParent.Valid() {
		return ErrInvalidRequest
	}
	if r.Routing != nil && !r.Routing.Valid() {
		return ErrInvalidRequest
	}
	if r.Actor == "" || r.Source == "" || r.ExternalKey == "" || r.ProjectID == "" || r.RepoID == "" || r.Text == "" || !r.Goal.Valid() {
		return ErrInvalidRequest
	}
	for _, a := range r.Attachments {
		if a.Ref == "" || a.Hash == "" {
			return ErrInvalidRequest
		}
	}
	return nil
}
func (r IntakeRequest) Scope() string {
	b, _ := json.Marshal([2]string{r.Source, r.ProjectID})
	return string(b)
}
func (r IntakeRequest) Hash() string {
	b, _ := json.Marshal(r)
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

type Run struct {
	Improvement     *ImprovementAuthorization `json:"improvement,omitempty"`
	ParentRunID     RunID                     `json:"parent_run_id,omitempty"`
	TrustSources    []TrustSourceRef          `json:"trust_sources"`
	ID              RunID                     `json:"id"`
	Request         IntakeRequest             `json:"request"`
	InputHash       string                    `json:"input_hash"`
	Status          RunStatus                 `json:"status"`
	Version         int64                     `json:"version"`
	PlanRevision    int64                     `json:"plan_revision"`
	WaitReason      string                    `json:"wait_reason"`
	CancelRequested bool                      `json:"cancel_requested"`
	CreatedAt       int64                     `json:"created_at"`
}
type Event struct {
	Sequence  int64  `json:"sequence"`
	RunID     RunID  `json:"run_id"`
	Kind      string `json:"kind"`
	EntityID  string `json:"entity_id"`
	Payload   string `json:"payload"`
	CreatedAt int64  `json:"created_at"`
}
