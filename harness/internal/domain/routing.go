package domain

import "slices"

// RoutingRequest is an explicit caller proposal, not execution authority.
// Runtime risk floors and approved workflow/grade settings still apply.
type RoutingRequest struct {
	Scope        *ScopeReview   `json:"scope,omitempty"`
	Assessment   TaskAssessment `json:"assessment"`
	Grade        string         `json:"grade"`
	RiskReviewed bool           `json:"risk_reviewed"`
}
type TaskAssessment struct {
	Intent                string   `json:"intent"`
	RequirementsClear     bool     `json:"requirements_clear"`
	SingleSlice           bool     `json:"single_slice"`
	NonNormativeConfirmed bool     `json:"non_normative_confirmed"`
	Paths                 []string `json:"paths"`
	RiskFlags             []string `json:"risk_flags"`
}

func (r RoutingRequest) Valid() bool {
	return slices.Contains([]string{"", "lean", "standard", "deep"}, r.Grade) && r.Assessment.Intent != "" && validDeclaredPaths(r.Assessment.Paths)
}
