package domain

import (
	"regexp"
	"slices"
)

var scopeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

type ActivationRequest struct {
	Kind               string      `json:"kind"`
	Scope              string      `json:"scope"`
	Snapshot           ArtifactRef `json:"snapshot"`
	ExpectedGeneration int64       `json:"expected_generation"`
	ApprovalRef        string      `json:"approval_ref"`
	Reason             string      `json:"reason"`
}

func (r ActivationRequest) Valid() bool {
	return slices.Contains([]string{"settings", "skills"}, r.Kind) && scopeName.MatchString(r.Scope) && r.Snapshot.Valid() && r.ExpectedGeneration >= 0 && r.ApprovalRef != "" && r.Reason != ""
}

type Activation struct {
	Kind        string      `json:"kind"`
	Scope       string      `json:"scope"`
	Generation  int64       `json:"generation"`
	Snapshot    ArtifactRef `json:"snapshot"`
	Actor       string      `json:"actor"`
	ApprovalRef string      `json:"approval_ref"`
	Reason      string      `json:"reason"`
	CreatedAt   int64       `json:"created_at"`
}
type WorkflowStep struct {
	ReviewDeferred bool        `json:"review_deferred,omitempty"`
	Name           string      `json:"name"`
	Kind           StepKind    `json:"kind"`
	Role           string      `json:"role"`
	Mutable        bool        `json:"mutable"`
	RequiredRoles  []string    `json:"required_roles"`
	Checks         []CheckSpec `json:"checks"`
	Requirements   []string    `json:"requirements"`
}
type DevelopmentSettings struct {
	Checks                []CheckSpec `json:"checks"`
	MaxRecoveryAttempts   int         `json:"max_recovery_attempts"`
	BlueprintApprovalMode string      `json:"blueprint_approval_mode"`
}
type WorkflowSettings struct {
	Development           *DevelopmentSettings `json:"development,omitempty"`
	ModelTimeBudgetMillis int64                `json:"model_time_budget_millis,omitempty"`
	Name                  string               `json:"name"`
	Version               string               `json:"version"`
	Grade                 string               `json:"grade"`
	BudgetCalls           int64                `json:"budget_calls"`
	GateReserve           int64                `json:"gate_reserve"`
	Roles                 []RolePolicy         `json:"roles"`
	Steps                 []WorkflowStep       `json:"steps"`
}
type SettingsSnapshot struct {
	Chat             *TierPolicy        `json:"chat,omitempty"`
	DecisionPins     []DecisionPin      `json:"decision_pins,omitempty"`
	DecisionMarkdown []string           `json:"decision_markdown,omitempty"`
	SchemaVersion    string             `json:"schema_version"`
	Kind             string             `json:"kind"`
	Scope            string             `json:"scope"`
	Workflows        []WorkflowSettings `json:"workflows"`
}

func (s SettingsSnapshot) Validate() error {
	if s.Chat != nil && !s.Chat.Valid() {
		return ErrInvalidRequest
	}
	for _, section := range s.DecisionMarkdown {
		if _, err := ReadDecision(section); err != nil {
			return err
		}
	}
	if s.SchemaVersion != "v2" || s.Kind != "settings" || !scopeName.MatchString(s.Scope) || len(s.Workflows) == 0 {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, w := range s.Workflows {
		key := w.Name + ":" + w.Grade
		if seen[key] || w.Name == "" || w.Version == "" || !slices.Contains([]string{"lean", "standard", "deep"}, w.Grade) || w.BudgetCalls <= 0 || w.GateReserve < 0 || w.GateReserve >= w.BudgetCalls || len(w.Steps) == 0 {
			return ErrInvalidRequest
		}
		seen[key] = true
		if err := validateWorkflowRoles(w); err != nil {
			return err
		}
		if _, err := w.ModelTimeBudget(); err != nil {
			return err
		}
	}
	return nil
}
func validateWorkflowRoles(w WorkflowSettings) error {
	roles := map[string]RolePolicy{}
	for _, r := range w.Roles {
		if _, exists := roles[r.Role]; exists || !r.ValidTemplate() {
			return ErrInvalidRequest
		}
		roles[r.Role] = r
	}
	names := map[string]bool{}
	for _, step := range w.Steps {
		role, exists := roles[step.Role]
		if !exists || step.Name == "" || names[step.Name] || !slices.Contains([]StepKind{StepWork, StepPlan, StepGate}, step.Kind) || (step.Mutable && (step.Kind == StepGate || role.Mode == "evaluate" || role.Mode == "inquiry")) {
			return ErrInvalidRequest
		}
		names[step.Name] = true
		for _, required := range step.RequiredRoles {
			p, exists := roles[required]
			if !exists || p.Mode != "evaluate" {
				return ErrInvalidRequest
			}
		}
		for _, check := range step.Checks {
			if !check.Valid() {
				return ErrInvalidRequest
			}
		}
		// Only ApplyDecisions may insert a decision into a step.
		for _, req := range step.Requirements {
			if _, err := ReadDecision(req); err == nil {
				return ErrInvalidRequest
			}
		}
		if len(step.Requirements) == 0 {
			return ErrInvalidRequest
		}
	}
	return nil
}
