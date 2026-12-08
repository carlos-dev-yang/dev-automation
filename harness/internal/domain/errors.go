package domain

import "errors"

var (
	ErrSkillReviewRequired   = errors.New("skill_review_required")
	ErrRecoveryExhausted     = errors.New("recovery_limit_exhausted")
	ErrInputBudget           = errors.New("bundle_budget_exceeded")
	ErrPreparationNotStarted = errors.New("preparation_not_started")
	ErrInvalidTransition     = errors.New("invalid_transition")
	ErrInvalidRequest        = errors.New("invalid_request")
	ErrBudgetExhausted       = errors.New("budget_exhausted")
	ErrConflict              = errors.New("conflict")
	ErrNotFound              = errors.New("not_found")
	ErrUnauthorized          = errors.New("unauthorized")
	ErrUnsupported           = errors.New("unsupported_workflow")
	ErrEvidenceUnavailable   = errors.New("evidence_unavailable")
)

type RunID string
type StepID string
type AttemptID string
type EffectID string
type WorkspaceID string

type KnownInt64 struct {
	Value int64 `json:"value"`
	Known bool  `json:"known"`
}
