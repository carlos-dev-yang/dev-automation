package domain

type ReplayCaseSelection struct {
	CaseID         string `json:"case_id"`
	Reason         string `json:"reason"`
	Iterations     int    `json:"iterations"`
	MinimumMatches int    `json:"minimum_matches"`
	MaxRegressions int    `json:"max_regressions"`
}

// ReplayPlanCommand omits expected values: they come from immutable Cases.
type ReplayPlanCommand struct {
	CommandID        string                `json:"command_id"`
	ProposalID       string                `json:"proposal_id"`
	Cases            []ReplayCaseSelection `json:"cases"`
	Baseline         ReplayConditions      `json:"baseline"`
	Candidate        ReplayConditions      `json:"candidate"`
	MaxCalls         int64                 `json:"max_calls"`
	MaxElapsedMillis int64                 `json:"max_elapsed_millis"`
	MaxCostMicros    KnownInt64            `json:"max_cost_micros"`
	Currency         string                `json:"currency"`
	Reason           string                `json:"reason"`
}

func (c ReplayPlanCommand) Validate() error {
	if !validEvolutionText(c.CommandID, 256) || !validEvolutionText(c.ProposalID, 256) || !validEvolutionText(c.Reason, 4096) || len(c.Cases) == 0 || len(c.Cases) > 16 || !c.Baseline.Valid() || !c.Candidate.Valid() {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, s := range c.Cases {
		if !validEvolutionText(s.CaseID, 256) || !validEvolutionText(s.Reason, 4096) || seen[s.CaseID] || s.Iterations <= 0 || s.Iterations > 20 || s.MinimumMatches <= 0 || s.MinimumMatches > s.Iterations || s.MaxRegressions < 0 || s.MaxRegressions >= s.Iterations {
			return ErrInvalidRequest
		}
		seen[s.CaseID] = true
	}
	return nil // Bound totals are checked by the fully assembled ReplaySpec.
}

type ReplayPlan struct {
	ID        string            `json:"id"`
	ProjectID string            `json:"project_id"`
	Actor     string            `json:"actor"`
	Command   ReplayPlanCommand `json:"command"`
	Spec      ReplaySpec        `json:"spec"`
	Status    string            `json:"status"`
	CreatedAt int64             `json:"created_at"`
}
