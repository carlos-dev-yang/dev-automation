package domain

import "slices"

type StepSpec struct {
	ManagedRoles   []string    `json:"managed_roles_v1,omitempty"`
	ManagedProof   bool        `json:"managed_proof,omitempty"`
	ReviewDeferred bool        `json:"review_deferred,omitempty"`
	Checks         []CheckSpec `json:"checks"`
	Requirements   []string    `json:"requirements"`
	Name           string      `json:"name"`
	Kind           StepKind    `json:"kind"`
	Role           string      `json:"role"`
	Mutable        bool        `json:"mutable"`
	WorkspaceID    WorkspaceID `json:"workspace_id"`
	TimeoutMillis  int64       `json:"timeout_millis"`
	RequiredRoles  []string    `json:"required_roles"`
}
type Plan struct {
	PlanningRetry              *PlanningRetrySource       `json:"planning_retry,omitempty"`
	Recovery                   *DevelopmentRecoverySource `json:"recovery,omitempty"`
	Development                *DevelopmentSource         `json:"development,omitempty"`
	Phase                      string                     `json:"phase,omitempty"`
	BlueprintBoundary          *BlueprintBoundary         `json:"blueprint_boundary,omitempty"`
	ModelTimeBudgetMillis      int64                      `json:"model_time_budget_millis,omitempty"`
	ModelTimeGateReserveMillis int64                      `json:"model_time_gate_reserve_millis,omitempty"`
	Source                     *SourceBinding             `json:"source,omitempty"`
	Snapshot                   ArtifactRef                `json:"snapshot"`
	Workflow                   string                     `json:"workflow"`
	Version                    string                     `json:"version"`
	ContractHash               string                     `json:"contract_hash"`
	InputRef                   string                     `json:"input_ref"`
	BudgetCalls                int64                      `json:"budget_calls"`
	GateReserve                int64                      `json:"gate_reserve"`
	Steps                      []StepSpec                 `json:"steps"`
}

func (p Plan) Validate() error {
	if !p.validDeferredReview() {
		return ErrInvalidRequest
	}
	if !p.validPlanningPhase() {
		return ErrInvalidRequest
	}
	if !p.validBlueprintBoundary() {
		return ErrInvalidRequest
	}
	if !p.validModelTimeBudget() {
		return ErrInvalidRequest
	}

	if !p.Source.ValidForWorkflow(p.Workflow) {
		return ErrInvalidRequest
	}
	if !p.validSnapshot() {
		return ErrInvalidRequest
	}

	if p.Workflow == "" || p.Version == "" || p.ContractHash == "" || p.InputRef == "" || p.BudgetCalls <= 0 || p.GateReserve < 0 || p.GateReserve >= p.BudgetCalls || len(p.Steps) == 0 {
		return ErrInvalidRequest
	}
	names := map[string]bool{}
	for _, s := range p.Steps {
		if s.Name == "" || names[s.Name] || !slices.Contains([]StepKind{StepWork, StepPlan, StepGate}, s.Kind) || s.Role == "" || s.TimeoutMillis <= 0 || s.TimeoutMillis > 86400000 {
			return ErrInvalidRequest
		}
		if s.Mutable && (s.WorkspaceID == "" || s.Kind == StepGate) {
			return ErrInvalidRequest
		}
		if err := s.validateVerification(); err != nil {
			return err
		}
		names[s.Name] = true
	}
	return nil
}

type PlanRecord struct {
	RunID    RunID
	Revision int64
	Plan     Plan
}
type Step struct {
	ID                     StepID
	RunID                  RunID
	PlanRevision, Version  int64
	Ordinal                int
	Spec                   StepSpec
	Status                 StepStatus
	CurrentAttemptID       AttemptID
	CurrentBatchID         string
	FinalizationsAllocated int
	NextPurpose            string
}
type Workspace struct {
	CreatedForRunID                                       RunID
	ID                                                    WorkspaceID
	ProjectID, RepoID, Path, Mode, Lifecycle, Reservation string
	OwnerRunID                                            RunID
	OwnerEffectID                                         EffectID
	Generation                                            int64
}
type Attempt struct {
	ModelTimeReservationMillis int64
	RawOutputRef               string
	Usage                      ExecutionUsage
	TranscriptRef              string
	ExitCode                   KnownInt64
	BatchID                    string
	StartOutcome               string
	Handle                     ExecutionHandle
	OutputRef                  string
	CleanupComplete, Dirty     bool
	ID                         AttemptID
	RunID                      RunID
	StepID                     StepID
	PlanRevision               int64
	WorkspaceID                WorkspaceID
	Generation                 int64
	Status                     AttemptStatus
	Role, Purpose, TokenHash   string
	TokenRevoked               bool
	Deadline                   int64
	InputRef                   string
	Mutable                    bool
}
type Claim struct {
	Attempt Attempt
	Token   string
	Step    Step
	Plan    Plan
}
type Effect struct {
	CleanupTryLimit                    int
	ExecutionTries                     int
	ManagementDeadline, NextEligibleAt int64
	ID                                 EffectID
	RunID                              RunID
	AttemptID                          AttemptID
	Kind, Key, State, Payload          string
	CreatedAt                          int64
}

func (p Plan) validSnapshot() bool {
	return p.Snapshot.ID == "" || (p.Snapshot.Valid() && p.InputRef == p.Snapshot.ID && p.ContractHash == p.Snapshot.ID)
}

func (p Plan) validBlueprintBoundary() bool {
	return p.BlueprintBoundary == nil || (p.Workflow == "dev-feature" && p.BlueprintBoundary.Valid() && int64(p.BlueprintBoundary.MaxRecoveryAttempts) <= p.BudgetCalls)
}

func (s StepSpec) validateVerification() error {
	checkNames := map[string]bool{}
	for _, check := range s.Checks {
		if !check.Valid() || checkNames[check.ID] {
			return ErrInvalidRequest
		}
		checkNames[check.ID] = true
	}
	roles := map[string]bool{}
	for _, role := range s.RequiredRoles {
		if role == "" || roles[role] {
			return ErrInvalidRequest
		}
		roles[role] = true
	}
	return nil
}

func (p Plan) validPlanningPhase() bool {
	if p.Recovery != nil && (p.Workflow != "dev-feature" || p.Phase != "execution" || p.BlueprintBoundary == nil || !p.Recovery.Valid(p.BlueprintBoundary.RunID, p.Recovery.ParentRevision+1, p.BlueprintBoundary.PlanRevision)) {
		return false
	}
	if p.Workflow == "dev-feature" {
		if p.BlueprintBoundary == nil {
			return false
		}
		if p.Phase == "planning" {
			return p.Development == nil
		}
		return p.Phase == "execution" && p.Development.Valid(p.BlueprintBoundary.PlanRevision)
	}
	return p.Phase == "" && p.BlueprintBoundary == nil && p.Development == nil
}

func (p Plan) validDeferredReview() bool {
	for i, s := range p.Steps {
		if !s.ReviewDeferred {
			continue
		}
		if p.Workflow != "dev-feature" || p.Phase != "execution" || p.Development == nil || s.Kind != StepWork || !s.Mutable || len(s.RequiredRoles) != 0 || i == len(p.Steps)-1 || slices.ContainsFunc(s.Checks, func(c CheckSpec) bool { return c.Required }) {
			return false
		}
		final := p.Steps[len(p.Steps)-1]
		if final.Kind != StepGate || final.Mutable || final.ReviewDeferred || len(final.RequiredRoles) != 2 || !slices.ContainsFunc(final.Checks, func(c CheckSpec) bool { return c.Required }) {
			return false
		}
	}
	return true
}
