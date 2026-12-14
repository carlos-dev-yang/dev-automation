package domain

import "slices"

type TrustSourceRef struct {
	Kind       string      `json:"kind"`
	Scope      string      `json:"scope"`
	Generation int64       `json:"generation"`
	Snapshot   ArtifactRef `json:"snapshot"`
}
type RolePolicy struct {
	Role               string   `json:"role"`
	Mode               string   `json:"mode"`
	Adapter            string   `json:"adapter"`
	Model              string   `json:"model"`
	Effort             string   `json:"effort"`
	SessionPolicy      string   `json:"session_policy"`
	ReportSchema       string   `json:"report_schema"`
	BundleID           string   `json:"bundle_id"`
	RequiredSkills     []string `json:"required_skills"`
	ContextBudgetBytes int      `json:"context_budget_bytes"`
	TimeoutMillis      int64    `json:"timeout_millis"`
	RequireMCP         bool     `json:"require_mcp"`
}

func (p RolePolicy) Valid() bool         { return p.BundleID != "" && p.validFields() }
func (p RolePolicy) ValidTemplate() bool { return p.BundleID == "" && p.validFields() }
func (p RolePolicy) validFields() bool {
	schema := "worker-v2"
	if p.Mode == "plan" {
		schema = "plan-v1"
	}
	if p.Mode == "evaluate" {
		schema = "evaluation-v2"
	}
	return p.Role != "" && slices.Contains([]string{"work", "plan", "inquiry", "evaluate"}, p.Mode) && p.Adapter != "" && p.Model != "" && p.Effort != "" && p.SessionPolicy == "fresh" && p.ReportSchema == schema && p.RequiredSkills != nil && p.ContextBudgetBytes > 0 && p.ContextBudgetBytes <= 4<<20 && p.TimeoutMillis > 0 && p.TimeoutMillis <= 86400000
}

// ExecutionContract is the immutable policy referenced by an ExecutionPlan, not
// a second mutable routing authority. Grade is a preset; each role is explicit.
type ExecutionContract struct {
	PlanningRetry   *PlanningRetrySource       `json:"planning_retry,omitempty"`
	Improvement     *ImprovementAuthorization  `json:"improvement,omitempty"`
	Recovery        *DevelopmentRecoverySource `json:"recovery,omitempty"`
	ReviewDeferred  bool                       `json:"review_deferred,omitempty"`
	Development     *DevelopmentSource         `json:"development,omitempty"`
	Source          *SourceBinding             `json:"source,omitempty"`
	DeclaredPaths   []string                   `json:"declared_paths"`
	SchemaVersion   string                     `json:"schema_version"`
	RunID           RunID                      `json:"run_id"`
	PlanRevision    int64                      `json:"plan_revision"`
	Workflow        string                     `json:"workflow"`
	WorkflowVersion string                     `json:"workflow_version"`
	Grade           string                     `json:"grade"`
	Input           ArtifactRef                `json:"input"`
	Sources         []TrustSourceRef           `json:"sources"`
	Requirements    []string                   `json:"requirements"`
	Checks          []CheckSpec                `json:"checks"`
	Roles           []RolePolicy               `json:"roles"`
}

func (c ExecutionContract) Validate() error {
	if c.PlanningRetry != nil && (c.Workflow != "dev-feature" || !c.PlanningRetry.Valid(c.RunID, c.PlanRevision)) {
		return ErrInvalidRequest
	}
	if c.Improvement != nil && c.Improvement.Proposal.Command.Validate() != nil {
		return ErrInvalidRequest
	}
	if !c.validDeferredReview() {
		return ErrInvalidRequest
	}

	if !c.validDevelopmentSource() {
		return ErrInvalidRequest
	}
	if !c.Source.ValidForWorkflow(c.Workflow) {
		return ErrInvalidRequest
	}
	if c.SchemaVersion != "v2" || c.RunID == "" || c.PlanRevision <= 0 || c.Workflow == "" || c.WorkflowVersion == "" || !slices.Contains([]string{"lean", "standard", "deep"}, c.Grade) || !c.Input.Valid() || len(c.Requirements) == 0 || c.Checks == nil || len(c.Roles) == 0 {
		return ErrInvalidRequest
	}
	if err := c.validateSources(); err != nil {
		return err
	}

	if !validDeclaredPaths(c.DeclaredPaths) {
		return ErrInvalidRequest
	}
	return c.validateRequirementsAndRoles()
}

func (c ExecutionContract) validateRequirementsAndRoles() error {
	roles := map[string]bool{}
	for _, role := range c.Roles {
		if !role.Valid() || roles[role.Role] {
			return ErrInvalidRequest
		}
		roles[role.Role] = true
	}
	requirements := map[string]bool{}
	for _, item := range c.Requirements {
		if item == "" || requirements[item] {
			return ErrInvalidRequest
		}
		requirements[item] = true
	}
	checks := map[string]bool{}
	for _, check := range c.Checks {
		if !check.Valid() || checks[check.ID] {
			return ErrInvalidRequest
		}
		checks[check.ID] = true
	}
	return nil
}

type ExecutorCapability struct {
	Adapter, Version               string
	Models, Efforts, ReportSchemas []string
	FreshSession, ManagedMCP       bool
}
type KnownString struct {
	Known bool   `json:"known"`
	Value string `json:"value"`
}
type ExecutionInputManifest struct {
	Delivery         string            `json:"delivery,omitempty"`
	GuideBytes       int               `json:"guide_bytes,omitempty"`
	TargetBody       *ArtifactRef      `json:"target_body,omitempty"`
	PlanningContext  *PlanningContext  `json:"planning_context,omitempty"`
	Progress         *Candidate        `json:"progress,omitempty"`
	Source           *SourceBinding    `json:"source,omitempty"`
	Binding          *ExecutionBinding `json:"binding,omitempty"`
	Bundle           ArtifactRef       `json:"bundle"`
	ReportSchema     ArtifactRef       `json:"report_schema"`
	SchemaVersion    string            `json:"schema_version"`
	AssemblerVersion string            `json:"assembler_version"`
	Template         ArtifactRef       `json:"template"`
	Contract         ArtifactRef       `json:"contract"`
	Prompt           ArtifactRef       `json:"prompt"`
	UserInput        ArtifactRef       `json:"user_input"`
	Summary          *ArtifactRef      `json:"summary,omitempty"`
	SummaryKind      string            `json:"summary_kind"`
	BundleID         string            `json:"bundle_id"`
	Target           *Target           `json:"target,omitempty"`
	Requested        RolePolicy        `json:"requested"`
	AdapterVersion   string            `json:"adapter_version"`
	EffectiveModel   KnownString       `json:"effective_model"`
	EffectiveEffort  KnownString       `json:"effective_effort"`
	EffectiveSession KnownString       `json:"effective_session"`
}

func (c ExecutionContract) validateSources() error {
	sources := map[string]bool{}
	for _, source := range c.Sources {
		if !slices.Contains([]string{"settings", "skills"}, source.Kind) || sources[source.Kind] || source.Scope == "" || source.Generation <= 0 || !source.Snapshot.Valid() {
			return ErrInvalidRequest
		}
		sources[source.Kind] = true
	}
	if !sources["settings"] || !sources["skills"] {
		return ErrInvalidRequest
	}
	return nil
}

func (c ExecutionContract) validDeferredReview() bool {
	if c.ReviewDeferred && (c.Development == nil || c.Workflow != "dev-feature" || slices.ContainsFunc(c.Checks, func(check CheckSpec) bool { return check.Required }) || slices.ContainsFunc(c.Roles, func(role RolePolicy) bool { return role.Mode != "work" })) {
		return false
	}
	return true
}
