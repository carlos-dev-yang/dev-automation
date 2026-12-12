package domain

import (
	"slices"
	"strings"
)

// ScopeReview is advisory. Neither the grade nor a repository match is a grant.
type ScopeReview struct {
	ContextHash string       `json:"context_hash,omitempty"`
	Advice      *ScopeAdvice `json:"advice,omitempty"`
	Probe       RunID        `json:"probe,omitempty"`
	Status      string       `json:"probe_status,omitempty"`
	Calls       *Budget      `json:"calls,omitempty"`
	Time        *Budget      `json:"model_time,omitempty"`

	OID          string   `json:"oid,omitempty"`
	Paths        []string `json:"paths"`
	Outcomes     int      `json:"outcomes"`
	Uncertainty  string   `json:"uncertainty"`
	Cost         string   `json:"failure_cost"`
	Design       string   `json:"design"`
	Verification string   `json:"verification"`
}

func AssessScope(text string, paths []string) ScopeReview {
	s := ScopeReview{Paths: paths, Outcomes: len(paths), Uncertainty: "low", Cost: "ordinary", Design: "lean", Verification: "direct"}
	if len(paths) > 1 && hasAny(strings.ToLower(text), "오타", "typo") {
		s.Outcomes = 1
		s.Verification = "integration"
	}
	if s.Outcomes != 1 {
		s.Uncertainty = "high"
		s.Design = "standard"
		s.Verification = "integration"
	}
	risk := strings.ToLower(text + " " + strings.Join(paths, " "))
	if hasAny(risk, "완료 판정", "잘못된 완료", "권한", "데이터 삭제", "completion", "permission", "/kernel/", "/domain/evaluation", "migration", "auth/", "billing") {
		s.Cost = "high"
		s.Verification = "deep"
	}
	return s
}

type ScopeAdvice struct {
	Results      []string `json:"results"`
	Dependencies []string `json:"dependencies"`
	Unknowns     []string `json:"unknowns"`
	Cost         string   `json:"failure_cost"`
	Reason       string   `json:"reason"`
	Design       string   `json:"design"`
	Verification string   `json:"verification"`
}

func (s *ScopeReview) ApplyAdvice(raw []byte) bool {
	var a ScopeAdvice
	if DecodeStrict(raw, &a) != nil || len(a.Results) == 0 || a.Dependencies == nil || a.Unknowns == nil || strings.TrimSpace(a.Reason) == "" {
		return false
	}
	if !slices.Contains([]string{"ordinary", "high"}, a.Cost) || !slices.Contains([]string{"lean", "standard", "deep"}, a.Design) || !slices.Contains([]string{"direct", "integration", "deep"}, a.Verification) {
		return false
	}
	for _, result := range a.Results {
		if strings.TrimSpace(result) == "" {
			return false
		}
	}
	s.Advice = &a
	s.Outcomes = len(a.Results)
	if a.Cost == "high" || a.Verification == "deep" {
		s.Cost = "high"
	}
	if s.Cost == "high" {
		s.Verification = "deep"
	} else if a.Verification == "integration" {
		s.Verification = "integration"
	}
	if s.OID != "" && len(s.Paths) > 0 && s.Outcomes == 1 && len(a.Unknowns) == 0 && len(a.Dependencies) == 0 {
		s.Uncertainty = "low"
		s.Design = a.Design
	} else {
		s.Uncertainty = "high"
		s.Design = "standard"
	}
	if a.Design == "deep" {
		s.Design = "deep"
	}
	return true
}
func (r IntakeRequest) DeepReview(paths []string) bool {
	return AssessScope(r.Text, paths).Cost == "high" || r.Routing != nil && r.Routing.Scope != nil && r.Routing.Scope.Verification == "deep"
}
