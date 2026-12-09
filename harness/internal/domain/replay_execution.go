package domain

import "slices"

// ReplayAssertion is an independently authored oracle stored with the Case.
// It is never included in the worker request or accepted from worker output.
type ReplayAssertion struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func ValidReplayAssertions(assertions []ReplayAssertion, expected []CaseExpectation) bool {
	if len(assertions) == 0 {
		return true
	} // Catalog-only cases remain recordable.
	if len(assertions) != len(expected) {
		return false
	}
	seen := map[string]bool{}
	for _, a := range assertions {
		if a.Kind != "output-equals" || len(a.Value) > 65536 || seen[a.ID] || !slices.ContainsFunc(expected, func(e CaseExpectation) bool { return e.ID == a.ID }) {
			return false
		}
		seen[a.ID] = true
	}
	return true
}

// ReplayEnvironment is host registration, never a caller assertion that a
// normal executor has magically acquired an external-effects sandbox.
type ReplayEnvironment struct {
	ID             string `json:"id"`
	ProjectID      string `json:"project_id"`
	Adapter        string `json:"adapter"`
	AdapterVersion string `json:"adapter_version"`
	ExternalMode   string `json:"external_mode"`
}

type ReplayStartCommand struct {
	CommandID        string           `json:"command_id"`
	PlanID           string           `json:"plan_id"`
	Parent           BudgetParent     `json:"parent"`
	Grade            string           `json:"grade"`
	BaselineSources  []TrustSourceRef `json:"baseline_sources"`
	CandidateSources []TrustSourceRef `json:"candidate_sources"`
	Reason           string           `json:"reason"`
}

func (c ReplayStartCommand) Valid() bool {
	return validEvolutionText(c.CommandID, 256) && validEvolutionText(c.PlanID, 256) && c.Parent.Valid() && slices.Contains([]string{"lean", "standard", "deep"}, c.Grade) && validEvolutionText(c.Reason, 4096) && len(c.BaselineSources) == 2 && len(c.CandidateSources) == 2
}

type ReplayBinding struct {
	ExecutionID   string           `json:"execution_id"`
	PlanID        string           `json:"plan_id"`
	CaseID        string           `json:"case_id"`
	Arm           string           `json:"arm"`
	Iteration     int              `json:"iteration"`
	Calls         int64            `json:"calls"`
	ElapsedMillis int64            `json:"elapsed_millis"`
	Conditions    ReplayConditions `json:"conditions"`
}

func (b ReplayBinding) Valid() bool {
	return b.ExecutionID != "" && b.PlanID != "" && b.CaseID != "" && (b.Arm == "baseline" || b.Arm == "candidate") && b.Iteration > 0 && b.Iteration <= 20 && b.Calls > 0 && b.Calls <= 1000 && b.ElapsedMillis > 0 && b.Conditions.Valid() && b.Conditions.Workflow == "inquiry"
}

type ReplaySlot struct {
	CaseID    string `json:"case_id"`
	Arm       string `json:"arm"`
	Iteration int    `json:"iteration"`
	RunID     RunID  `json:"run_id"`
}
type ReplayExecution struct {
	ID        string             `json:"id"`
	ProjectID string             `json:"project_id"`
	Actor     string             `json:"actor"`
	Command   ReplayStartCommand `json:"command"`
	Slots     []ReplaySlot       `json:"slots"`
	CreatedAt int64              `json:"created_at"`
}

// CheckReplayPlan keeps an approved comparison from widening through manual
// plans, a different workflow or a refunded retry budget.
func (r Run) CheckReplayPlan(p Plan) error {
	b := r.Request.Replay
	if b == nil {
		return nil
	}
	if !b.Valid() || p.Workflow != "inquiry" || p.Version != b.Conditions.WorkflowVersion || len(p.Steps) != 1 || p.Steps[0].Mutable || p.Steps[0].Kind != StepWork || len(p.Steps[0].RequiredRoles) != 0 || len(p.Steps[0].Checks) != 0 || p.BudgetCalls > b.Calls || p.ModelTimeBudgetMillis <= 0 || p.ModelTimeBudgetMillis > b.ElapsedMillis || p.Steps[0].TimeoutMillis > b.ElapsedMillis {
		return ErrInvalidRequest
	}
	return nil
}
