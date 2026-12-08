package domain

// BudgetParent is explicit owner authorization to charge a bounded follow-up to
// an existing goal. It does not authorize a recursive autonomous improvement.
type BudgetParent struct {
	RunID           RunID  `json:"run_id"`
	ExpectedVersion int64  `json:"expected_version"`
	Reason          string `json:"reason"`
}

func (p BudgetParent) Valid() bool {
	return validEvolutionText(string(p.RunID), 256) && p.ExpectedVersion > 0 && validEvolutionText(p.Reason, 4096)
}
