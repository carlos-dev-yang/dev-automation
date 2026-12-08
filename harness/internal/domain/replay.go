package domain

// ReplayConditions identify one deliberately selected comparison arm. Different
// arms may change versions/models, but observations must match their own arm.
// These are observed identities, not a claim that provider output is repeatable.
type ReplayConditions struct {
	Model           string `json:"model"`
	Effort          string `json:"effort"`
	SessionPolicy   string `json:"session_policy"`
	Adapter         string `json:"adapter"`
	AdapterVersion  string `json:"adapter_version"`
	Workflow        string `json:"workflow"`
	WorkflowVersion string `json:"workflow_version"`
	PolicyVersion   string `json:"policy_version"`
	SkillVersion    string `json:"skill_version"`
	TemplateVersion string `json:"template_version"`
	Environment     string `json:"environment"`
}

func (c ReplayConditions) Valid() bool {
	for _, value := range []string{c.Model, c.Effort, c.Adapter, c.AdapterVersion, c.Workflow, c.WorkflowVersion, c.PolicyVersion, c.SkillVersion, c.TemplateVersion, c.Environment} {
		if !validEvolutionText(value, 256) {
			return false
		}
	}
	return c.SessionPolicy == "fresh"
}

type ReplayCaseSpec struct {
	CaseID         string            `json:"case_id"`
	CaseHash       string            `json:"case_hash"`
	Expected       []CaseExpectation `json:"expected"`
	Iterations     int               `json:"iterations"`
	MinimumMatches int               `json:"minimum_matches"`
	MaxRegressions int               `json:"max_regressions"`
}

func (c ReplayCaseSpec) Valid() bool {
	hash := ArtifactRef{ID: "sha256:" + c.CaseHash, Hash: c.CaseHash}
	if !validEvolutionText(c.CaseID, 256) || !hash.Valid() || c.Iterations <= 0 || c.Iterations > 20 || c.MinimumMatches <= 0 || c.MinimumMatches > c.Iterations || c.MaxRegressions < 0 || c.MaxRegressions >= c.Iterations || len(c.Expected) == 0 || len(c.Expected) > 32 {
		return false
	}
	seen := map[string]bool{}
	for _, e := range c.Expected {
		if !validEvolutionText(e.ID, 256) || !validEvolutionText(e.Description, 4096) || (e.Verdict != Pass && e.Verdict != Fail) || seen[e.ID] {
			return false
		}
		seen[e.ID] = true
	}
	return true
}

type ReplaySpec struct {
	Baseline         ReplayConditions `json:"baseline"`
	Candidate        ReplayConditions `json:"candidate"`
	Cases            []ReplayCaseSpec `json:"cases"`
	MaxCalls         int64            `json:"max_calls"`
	MaxElapsedMillis int64            `json:"max_elapsed_millis"`
	MaxCostMicros    KnownInt64       `json:"max_cost_micros"`
	Currency         string           `json:"currency"`
}

func (s ReplaySpec) Validate() error {
	if !s.Baseline.Valid() || !s.Candidate.Valid() || len(s.Cases) == 0 || len(s.Cases) > 16 || s.MaxCalls <= 0 || s.MaxCalls > 1000 || s.MaxElapsedMillis <= 0 || s.MaxElapsedMillis > 86400000 {
		return ErrInvalidRequest
	}
	if s.MaxCostMicros.Value < 0 || (!s.MaxCostMicros.Known && (s.MaxCostMicros.Value != 0 || s.Currency != "")) || (s.MaxCostMicros.Known && !replayCurrency(s.Currency)) {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	var minimumCalls int64
	for _, c := range s.Cases {
		if !c.Valid() || seen[c.CaseID] {
			return ErrInvalidRequest
		}
		seen[c.CaseID] = true
		minimumCalls += int64(c.Iterations) * 2
	}
	if minimumCalls > s.MaxCalls {
		return ErrInvalidRequest
	}
	return nil
}

func replayCurrency(s string) bool {
	return len(s) == 3 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z' && s[2] >= 'A' && s[2] <= 'Z'
}

type ReplayCriterion struct {
	ID      string  `json:"id"`
	Verdict Verdict `json:"verdict"`
}

// ReplayObservation requires a trusted collector to bind execution, condition
// identities, usage and report bytes. It is not a public worker submission.
type ReplayObservation struct {
	CaseID      string            `json:"case_id"`
	Arm         string            `json:"arm"`
	Iteration   int               `json:"iteration"`
	ExecutionID string            `json:"execution_id"`
	Conditions  *ReplayConditions `json:"conditions,omitempty"`
	Results     []ReplayCriterion `json:"results"`
	Evidence    []ArtifactRef     `json:"evidence"`
	Calls       int64             `json:"calls"`
	Usage       ExecutionUsage    `json:"usage"`
}

type ReplayCaseComparison struct {
	CaseID           string `json:"case_id"`
	BaselineMatches  int    `json:"baseline_matches"`
	CandidateMatches int    `json:"candidate_matches"`
	BaselineSamples  int    `json:"baseline_samples"`
	CandidateSamples int    `json:"candidate_samples"`
}

type ReplayComparison struct {
	Quality       Verdict                `json:"quality"`
	BudgetStatus  string                 `json:"budget_status"`
	Cases         []ReplayCaseComparison `json:"cases"`
	Calls         int64                  `json:"calls"`
	ElapsedMillis KnownInt64             `json:"elapsed_millis"`
	CostMicros    KnownInt64             `json:"cost_micros"`
	Currency      string                 `json:"currency"`
	Reasons       []string               `json:"reasons"`
}
