package domain

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// GoalProposal is an explainable, conservative suggestion. It is not admission,
// a model observation or approval of any external effect.
type GoalProposal struct {
	ProposedCalls     *Budget        `json:"proposed_calls,omitempty"`
	ProposedTime      *Budget        `json:"proposed_model_time,omitempty"`
	Exploration       *ScopeReview   `json:"exploration,omitempty"`
	Text              string         `json:"text"`
	Goal              CompletionGoal `json:"goal"`
	Routing           RoutingRequest `json:"routing"`
	NeedsConfirmation bool           `json:"needs_confirmation"`
	Question          string         `json:"question,omitempty"`
	Workflow          string         `json:"workflow,omitempty"`
	Stages            []RolePolicy   `json:"stages"`
	SettingsSnapshot  *ArtifactRef   `json:"settings_snapshot,omitempty"`
}

func hasAny(text string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
func ProposeNaturalGoal(text string) (GoalProposal, error) {
	p := GoalProposal{Text: text, Goal: GoalValidated, NeedsConfirmation: true, Question: "원하는 결과와 변경 범위를 확인해 주세요.", Stages: []RolePolicy{}, Routing: RoutingRequest{Grade: "standard", Assessment: TaskAssessment{Intent: "code", Paths: []string{}, RiskFlags: []string{}}}}
	if strings.TrimSpace(text) == "" || len(text) > 128<<10 || !utf8.ValidString(text) {
		return p, ErrInvalidRequest
	}
	return p, nil
}
func parseWorkCommand(rest string) (ChannelCommand, error) {
	grade, rest := commandWord(rest)
	paths, body := commandWord(rest)
	if !slices.Contains([]string{"lean", "standard", "deep"}, grade) || strings.TrimSpace(body) == "" {
		return ChannelCommand{}, ErrInvalidRequest
	}
	routing := RoutingRequest{Grade: grade, RiskReviewed: true, Assessment: TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: !strings.Contains(paths, ","), Paths: strings.Split(paths, ","), RiskFlags: []string{}}}
	if !routing.Valid() || len(routing.Assessment.Paths) > 64 {
		return ChannelCommand{}, ErrInvalidRequest
	}
	// This explicit command approves local candidate work only, never sync/merge.
	return ChannelCommand{Action: "work", Routing: &routing}, nil
}
