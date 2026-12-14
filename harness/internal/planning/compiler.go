// Package planning binds pure workflow rules to immutable approved sources.
// It prepares artifacts but never activates plans or allocates execution.
package planning

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"slices"
)

type Compiler struct {
	checkCommands map[string]bool
	store         ports.EvidenceStore
	capabilities  map[string]domain.ExecutorCapability
}

type Option func(*Compiler)

// WithCheckCommands restricts compilation to the runtime's registered command
// names. An empty list disables all checks; omitted is for independent compilers.
func WithCheckCommands(names []string) Option {
	return func(c *Compiler) {
		c.checkCommands = map[string]bool{}
		for _, name := range names {
			c.checkCommands[name] = true
		}
	}
}
func New(store ports.EvidenceStore, capabilities []domain.ExecutorCapability, options ...Option) *Compiler {
	c := &Compiler{store: store, capabilities: map[string]domain.ExecutorCapability{}}
	for _, cap := range capabilities {
		cap.Models = slices.Clone(cap.Models)
		cap.Efforts = slices.Clone(cap.Efforts)
		cap.ReportSchemas = slices.Clone(cap.ReportSchemas)
		c.capabilities[cap.Adapter] = cap
	}
	for _, option := range options {
		option(c)
	}
	return c
}

type roleBundle struct {
	Role string             `json:"role"`
	Ref  domain.ArtifactRef `json:"ref"`
}
type boundStep struct {
	Spec     domain.StepSpec    `json:"spec"`
	Contract domain.ArtifactRef `json:"contract"`
	Bundles  []roleBundle       `json:"bundles"`
}
type planSnapshot struct {
	PlanningRetry              *domain.PlanningRetrySource       `json:"planning_retry,omitempty"`
	Improvement                *domain.ImprovementAuthorization  `json:"improvement,omitempty"`
	Recovery                   *domain.DevelopmentRecoverySource `json:"recovery,omitempty"`
	Development                *domain.DevelopmentSource         `json:"development,omitempty"`
	Phase                      string                            `json:"phase,omitempty"`
	BlueprintBoundary          *domain.BlueprintBoundary         `json:"blueprint_boundary,omitempty"`
	ModelTimeBudgetMillis      int64                             `json:"model_time_budget_millis,omitempty"`
	ModelTimeGateReserveMillis int64                             `json:"model_time_gate_reserve_millis,omitempty"`
	Source                     *domain.SourceBinding             `json:"source,omitempty"`
	SchemaVersion              string                            `json:"schema_version"`
	RunID                      domain.RunID                      `json:"run_id"`
	PlanRevision               int64                             `json:"plan_revision"`
	Workflow                   string                            `json:"workflow"`
	Version                    string                            `json:"version"`
	Grade                      string                            `json:"grade"`
	BudgetCalls                int64                             `json:"budget_calls"`
	GateReserve                int64                             `json:"gate_reserve"`
	Assessment                 workflow.Assessment               `json:"assessment"`
	Input                      domain.ArtifactRef                `json:"input"`
	Sources                    []domain.TrustSourceRef           `json:"sources"`
	Steps                      []boundStep                       `json:"steps"`
}

func (p planSnapshot) plan(ref domain.ArtifactRef) domain.Plan {
	result := domain.Plan{PlanningRetry: p.PlanningRetry, Recovery: p.Recovery, Development: p.Development, Phase: p.Phase, BlueprintBoundary: p.BlueprintBoundary, ModelTimeBudgetMillis: p.ModelTimeBudgetMillis, ModelTimeGateReserveMillis: p.ModelTimeGateReserveMillis, Source: p.Source.Clone(), Snapshot: ref, Workflow: p.Workflow, Version: p.Version, ContractHash: ref.ID, InputRef: ref.ID, BudgetCalls: p.BudgetCalls, GateReserve: p.GateReserve}
	for _, s := range p.Steps {
		result.Steps = append(result.Steps, s.Spec)
	}
	return result
}
func (c *Compiler) save(ctx context.Context, value any) (domain.ArtifactRef, error) {
	raw, err := domain.EncodeStrict(value)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return c.saveBytes(ctx, raw)
}
func (c *Compiler) saveBytes(ctx context.Context, raw []byte) (domain.ArtifactRef, error) {
	stage, err := c.store.Stage(ctx, bytes.NewReader(raw), 4<<20)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return c.store.Finalize(ctx, stage)
}
func (c *Compiler) settings(ctx context.Context, sources []domain.TrustSourceRef, run domain.Run, paths []string, workflowID, grade string) (domain.WorkflowSettings, domain.ArtifactRef, error) {
	project := run.Request.ProjectID
	var settings domain.SettingsSnapshot
	var skills domain.ArtifactRef
	seen := map[string]bool{}
	for _, source := range sources {
		if seen[source.Kind] || source.Generation <= 0 || (source.Scope != "global" && source.Scope != project) {
			return domain.WorkflowSettings{}, skills, domain.ErrInvalidRequest
		}
		seen[source.Kind] = true
		if err := trust.New(c.store).Validate(ctx, source.Kind, source.Scope, source.Snapshot); err != nil {
			return domain.WorkflowSettings{}, skills, err
		}
		switch source.Kind {
		case "settings":
			raw, err := c.store.Read(ctx, source.Snapshot)
			if err != nil {
				return domain.WorkflowSettings{}, skills, err
			}
			if err := domain.DecodeStrict(raw, &settings); err != nil {
				return domain.WorkflowSettings{}, skills, err
			}
		case "skills":
			skills = source.Snapshot
		default:
			return domain.WorkflowSettings{}, skills, domain.ErrUnsupported
		}
	}
	if !skills.Valid() || !seen["settings"] {
		return domain.WorkflowSettings{}, skills, domain.ErrEvidenceUnavailable
	}
	for _, w := range settings.Workflows {
		if w.Name == workflowID && w.Grade == grade {
			if err := workflow.ValidateSettings(w); err != nil {
				return w, skills, err
			}
			if run.Request.Source == "scope-probe" && workflowID == "inquiry" {
				w.BudgetCalls = 1
				w.GateReserve = 0
				w.ModelTimeBudgetMillis = w.Roles[0].TimeoutMillis
			}
			if run.Request.Chat != nil {
				if settings.Chat == nil {
					return w, skills, domain.ErrUnsupported
				}
				assigned, e := settings.Chat.Assign(w, run.Request.Chat)
				if e != nil {
					return w, skills, e
				}
				w = assigned
			}
			w, err := settings.ApplyDecisions(run, w, paths)
			if err == nil {
				w, err = w.WithObligations(run.Request, paths)
				if err == nil && w.Name == "quick-code" && run.PlanRevision > 1 {
					w.Steps[0].Requirements = append(w.Steps[0].Requirements, domain.RestoredIntent(run))
				}
			}
			return w, skills, err
		}
	}
	return domain.WorkflowSettings{}, skills, domain.ErrUnsupported
}
func (c *Compiler) Compile(ctx context.Context, run domain.Run, a workflow.Assessment, grade string, workspace domain.WorkspaceID) (domain.Plan, error) {
	return c.compile(ctx, run, a, grade, workspace, nil)
}
func (c *Compiler) CompileFromSource(ctx context.Context, run domain.Run, a workflow.Assessment, grade string, workspace domain.WorkspaceID, source domain.SourceBinding) (domain.Plan, error) {
	if !source.Valid() || source.ProjectID != run.Request.ProjectID || source.RepoID != run.Request.RepoID || workspace == "" {
		return domain.Plan{}, domain.ErrInvalidRequest
	}
	return c.compile(ctx, run, a, grade, workspace, &source)
}
func (c *Compiler) compile(ctx context.Context, run domain.Run, a workflow.Assessment, grade string, workspace domain.WorkspaceID, pinned *domain.SourceBinding) (domain.Plan, error) {
	if err := improvementAssessment(run, a); err != nil {
		return domain.Plan{}, err
	}
	id, err := workflow.Select(a)
	if err != nil {
		return domain.Plan{}, err
	}
	if run.Status != domain.RunPlanning || run.CancelRequested || run.Request.Hash() != run.InputHash || run.PlanRevision <= 0 {
		return domain.Plan{}, domain.ErrConflict
	}
	if (id == "inquiry") != (run.Request.Goal == domain.GoalAnswer) {
		return domain.Plan{}, domain.ErrInvalidRequest
	}
	settings, skills, err := c.settings(ctx, run.TrustSources, run, a.Paths, id, grade)
	if err != nil {
		return domain.Plan{}, err
	}
	settings, err = replaySettings(run, settings)
	if err != nil {
		return domain.Plan{}, err
	}
	settings, err = improvementSettings(run, settings)
	if err != nil {
		return domain.Plan{}, err
	}
	input, err := c.save(ctx, run.Request)
	if err != nil {
		return domain.Plan{}, err
	}
	timeBudget, err := settings.ModelTimeBudget()
	if err != nil {
		return domain.Plan{}, err
	}
	p := planSnapshot{ModelTimeBudgetMillis: timeBudget.Limit, ModelTimeGateReserveMillis: timeBudget.GateReserve, Source: pinned.Clone(), SchemaVersion: "v2", RunID: run.ID, PlanRevision: run.PlanRevision, Workflow: id, Version: settings.Version, Grade: grade, BudgetCalls: settings.BudgetCalls, GateReserve: settings.GateReserve, Assessment: a, Input: input, Sources: run.TrustSources}
	p.Improvement = run.Improvement
	catalog, err := skillset.LoadSnapshot(ctx, c.store, skills)
	if err != nil {
		return domain.Plan{}, err
	}
	steps := settings.Steps
	if id == "dev-feature" {
		p.Phase = "planning"
		p.BlueprintBoundary = developmentBoundary(run.ID, run.PlanRevision, a.Paths, settings)
		steps = steps[:3]
		if err := c.supportedChecks(settings.Development.Checks); err != nil {
			return domain.Plan{}, err
		}
	}
	for _, step := range steps {
		for _, check := range step.Checks {
			if c.checkCommands != nil && !c.checkCommands[check.Command] {
				return domain.Plan{}, domain.ErrUnsupported
			}
		}
		bound, err := c.bindStep(ctx, run, settings, step, a.Paths, workspace, input, skills, catalog, pinned, nil, nil, nil)
		if err != nil {
			return domain.Plan{}, err
		}
		p.Steps = append(p.Steps, bound)
	}
	ref, err := c.save(ctx, p)
	if err != nil {
		return domain.Plan{}, err
	}
	plan := p.plan(ref)
	return plan, plan.Validate()
}
func stepSpec(step domain.WorkflowStep, roles []domain.RolePolicy, workspace domain.WorkspaceID) domain.StepSpec {
	var timeout int64
	var managed bool
	var required []string
	for _, role := range roles {
		if role.RequireMCP && (role.Role == step.Role || slices.Contains(step.RequiredRoles, role.Role)) {
			required = append(required, role.Role)
		}
		if role.Role == step.Role {
			timeout = role.TimeoutMillis
			managed = role.Mode == "inquiry" && role.RequireMCP
		}
	}
	return domain.StepSpec{ManagedRoles: required, ManagedProof: managed, ReviewDeferred: step.ReviewDeferred, Name: step.Name, Kind: step.Kind, Role: step.Role, Mutable: step.Mutable, WorkspaceID: workspace, TimeoutMillis: timeout, RequiredRoles: step.RequiredRoles, Checks: step.Checks, Requirements: step.Requirements}
}
func (c *Compiler) bindStep(ctx context.Context, run domain.Run, w domain.WorkflowSettings, step domain.WorkflowStep, paths []string, workspace domain.WorkspaceID, input, source domain.ArtifactRef, catalog *skillset.Catalog, pinned *domain.SourceBinding, development *domain.DevelopmentSource, recovery *domain.DevelopmentRecoverySource, planningRetry *domain.PlanningRetrySource) (boundStep, error) {
	bound := boundStep{Spec: stepSpec(step, w.Roles, workspace), Bundles: []roleBundle{}}
	contract := domain.ExecutionContract{PlanningRetry: planningRetry, Recovery: recovery, ReviewDeferred: step.ReviewDeferred, Development: development, Source: pinned.Clone(), DeclaredPaths: slices.Clone(paths), SchemaVersion: "v2", RunID: run.ID, PlanRevision: run.PlanRevision, Workflow: w.Name, WorkflowVersion: w.Version, Grade: w.Grade, Input: input, Sources: run.TrustSources, Requirements: step.Requirements, Checks: step.Checks}
	contract.Improvement = run.Improvement
	if contract.Checks == nil {
		contract.Checks = []domain.CheckSpec{}
	}
	for _, role := range w.Roles {
		if role.Role != step.Role && !slices.Contains(step.RequiredRoles, role.Role) {
			continue
		}
		cap, ok := c.capabilities[role.Adapter]
		if !ok || !capabilitySupports(role, cap) {
			return bound, domain.ErrUnsupported
		}
		bundle, err := catalog.Select(skillset.WorkflowQuery(run.Request.ProjectID, step, role))
		if err != nil {
			return bound, err
		}
		ref, err := skillset.SaveBundle(ctx, c.store, source, bundle)
		if err != nil {
			return bound, err
		}
		bound.Bundles = append(bound.Bundles, roleBundle{Role: role.Role, Ref: ref})
		role.BundleID = bundle.ID
		contract.Roles = append(contract.Roles, role)
	}
	if err := contract.Validate(); err != nil {
		return bound, err
	}
	ref, err := c.save(ctx, contract)
	bound.Contract = ref
	return bound, err
}
func capabilitySupports(p domain.RolePolicy, c domain.ExecutorCapability) bool {
	return p.Adapter == c.Adapter && c.Version != "" && c.FreshSession && (!p.RequireMCP || c.ManagedMCP) && slices.Contains(c.Models, p.Model) && slices.Contains(c.Efforts, p.Effort) && slices.Contains(c.ReportSchemas, p.ReportSchema)
}
