package domain

import (
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// EvolutionFinding is the persistent investigation record. Finding in a gate
// Report is only that evaluator's observation, not a confirmed root cause.
type EvolutionFinding struct {
	ID             string            `json:"id"`
	ProjectID      string            `json:"project_id"`
	Owner          string            `json:"owner"`
	SourceKind     string            `json:"source_kind"`
	SourceID       string            `json:"source_id"`
	Source         FeedbackRecord    `json:"source"`
	Version        int64             `json:"version"`
	Status         string            `json:"status"`
	Hypotheses     []CauseHypothesis `json:"hypotheses"`
	ConfirmedCause string            `json:"confirmed_cause"`
	Severity       Severity          `json:"severity"`
	AffectedScope  []string          `json:"affected_scope"`
	LastReviewID   string            `json:"last_review_id"`
	CreatedAt      int64             `json:"created_at"`
}

type CauseHypothesis struct {
	Cause  string `json:"cause"`
	Reason string `json:"reason"`
}

type FindingReviewCommand struct {
	CommandID       string            `json:"command_id"`
	ExpectedVersion int64             `json:"expected_version"`
	Disposition     string            `json:"disposition"`
	Cause           string            `json:"cause"`
	Hypotheses      []CauseHypothesis `json:"hypotheses"`
	Evidence        []ArtifactRef     `json:"evidence"`
	Severity        Severity          `json:"severity"`
	AffectedScope   []string          `json:"affected_scope"`
	Reason          string            `json:"reason"`
}

type FindingReview struct {
	FindingID string               `json:"finding_id"`
	Actor     string               `json:"actor"`
	Command   FindingReviewCommand `json:"command"`
	Result    EvolutionFinding     `json:"result"`
	CreatedAt int64                `json:"created_at"`
}

type FindingHistory struct {
	Finding     EvolutionFinding `json:"finding"`
	Reviews     []FindingReview  `json:"reviews"`
	NextVersion int64            `json:"next_version"`
}

func validEvolutionText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= max && utf8.ValidString(s)
}
func validCause(s string) bool {
	return slices.Contains([]string{"skill", "model", "process", "harness", "environment", "requirements"}, s)
}
func (c FindingReviewCommand) Validate() error {
	if !validEvolutionText(c.CommandID, 256) || c.ExpectedVersion <= 0 || !validEvolutionText(c.Reason, 8192) || !slices.Contains([]string{"hypothesis", "confirmed", "dismissed"}, c.Disposition) || !slices.Contains([]Severity{Low, Medium, Critical}, c.Severity) {
		return ErrInvalidRequest
	}
	if c.Hypotheses == nil || len(c.Hypotheses) > 6 || c.Evidence == nil || len(c.Evidence) > 16 || len(c.AffectedScope) == 0 || len(c.AffectedScope) > 32 {
		return ErrInvalidRequest
	}
	causes := map[string]bool{}
	for _, h := range c.Hypotheses {
		if !validCause(h.Cause) || !validEvolutionText(h.Reason, 4096) || causes[h.Cause] {
			return ErrInvalidRequest
		}
		causes[h.Cause] = true
	}
	if (c.Disposition == "confirmed" && (!causes[c.Cause] || len(c.Evidence) == 0)) || (c.Disposition != "confirmed" && c.Cause != "") || (c.Disposition == "hypothesis" && len(c.Hypotheses) == 0) {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, ref := range c.Evidence {
		if !ref.Valid() || seen[ref.ID] {
			return ErrInvalidRequest
		}
		seen[ref.ID] = true
	}
	for _, scope := range c.AffectedScope {
		if !validEvolutionText(scope, 256) {
			return ErrInvalidRequest
		}
	}
	return nil
}

type FindingVersion struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}
type ImprovementProposalCommand struct {
	CommandID       string           `json:"command_id"`
	Findings        []FindingVersion `json:"findings"`
	Kind            string           `json:"kind"`
	Paths           []string         `json:"paths"`
	Hypothesis      string           `json:"hypothesis"`
	ExpectedBenefit string           `json:"expected_benefit"`
	MaxCalls        int64            `json:"max_calls"`
	Reason          string           `json:"reason"`
}
type ImprovementProposal struct {
	ID        string                     `json:"id"`
	ProjectID string                     `json:"project_id"`
	Actor     string                     `json:"actor"`
	Command   ImprovementProposalCommand `json:"command"`
	Status    string                     `json:"status"`
	CreatedAt int64                      `json:"created_at"`
}

func (c ImprovementProposalCommand) Validate() error {
	if !validEvolutionText(c.CommandID, 256) || !slices.Contains([]string{"skill", "control"}, c.Kind) || !validEvolutionText(c.Hypothesis, 8192) || !validEvolutionText(c.ExpectedBenefit, 4096) || !validEvolutionText(c.Reason, 4096) || c.MaxCalls <= 0 || c.MaxCalls > 1000 || len(c.Findings) == 0 || len(c.Findings) > 32 || len(c.Paths) == 0 || len(c.Paths) > 64 {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, f := range c.Findings {
		if !validEvolutionText(f.ID, 256) || f.Version <= 0 || seen[f.ID] {
			return ErrInvalidRequest
		}
		seen[f.ID] = true
	}
	for _, p := range c.Paths {
		if !validEvolutionText(p, 1024) || strings.ContainsAny(p, "\\\x00\r\n") || path.IsAbs(p) || path.Clean(p) != p || p == "." || p == ".." || strings.HasPrefix(p, "../") {
			return ErrInvalidRequest
		}
		if c.Kind == "skill" && p != "skills" && !strings.HasPrefix(p, "skills/") {
			return ErrInvalidRequest
		}
	}
	return nil
}
