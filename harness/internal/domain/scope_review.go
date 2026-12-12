package domain

import "strings"

// ScopeReview is advisory. Neither the grade nor a repository match is a grant.
type ScopeReview struct {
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
	if len(paths) != 1 {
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
