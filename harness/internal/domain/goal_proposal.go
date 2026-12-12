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
	lower := strings.ToLower(text)
	remote := hasAny(lower, "배포", "push", "merge", "병합", "delete", "삭제", "결제", "send", "전송")
	mutation := remote || hasAny(lower, "수정", "구현", "추가", "바꿔", "변경", "만들", "fix", "implement", "change", "create", "update", "write", "add ")
	question := hasAny(lower, "설명", "분석", "어떻게", "왜", "알려", "what ", "how ", "why ", "explain", "describe", "?")
	if question && !mutation {
		p.Goal = GoalAnswer
		p.Routing = RoutingRequest{Grade: "lean", Assessment: TaskAssessment{Intent: "inquiry", RequirementsClear: true, Paths: []string{}, RiskFlags: []string{}}}
		p.NeedsConfirmation = false
		p.Question = ""
		p.Workflow = "inquiry"
		return p, nil
	}
	if remote {
		p.Routing.Grade = "deep"
		p.Routing.Assessment.RiskFlags = []string{"external_effect_confirmation"}
		p.Question = "외부 행동의 대상과 권한을 별도로 확인해야 합니다. 이 제안은 외부 쓰기를 승인하지 않습니다."
	}
	if mutation && !remote && hasAny(lower, "간단", "오타", "small", "simple", "typo") {
		p.Routing.Grade = "lean"
		// Scope is chosen only after source exploration.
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
