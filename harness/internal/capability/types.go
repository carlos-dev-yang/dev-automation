package capability

import (
	"context"
	"errors"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/runner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

var (
	ErrInvalidInput          = errors.New("invalid capability input")
	ErrProjectOutsideAllowed = errors.New("project path is outside allowed workspace boundary")
	ErrStoreUnavailable      = errors.New("state store unavailable in standalone mode")
	ErrReportNotFound        = errors.New("report not found")
)

// --- 5 Canonical Narrow-Door Contracts ---

// GuideInput is Door 1 (Read): caller states intent and optional context; harness internally routes stage & stacks.
type GuideInput struct {
	Intent      string   `json:"intent,omitempty"`
	Query       string   `json:"query,omitempty"` // alias for Intent
	Stage       string   `json:"stage,omitempty"` // auto (default) | design | dev | verify | evolve
	Project     string   `json:"project,omitempty"`
	ProjectPath string   `json:"project_path,omitempty"`
	ServiceType string   `json:"service_type,omitempty"`
	Stacks      []string `json:"stacks,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	Channel     string   `json:"channel,omitempty"`
	Detail      string   `json:"detail,omitempty"`
	MaxSkills   int      `json:"max_skills,omitempty"`
	Caller      string   `json:"caller,omitempty"`
}

// GuideOutput wraps the composed skill bundle with internal routing transparency.
type GuideOutput struct {
	RoutedDomain  string                  `json:"routed_domain"`
	RoutingReason string                  `json:"routing_reason"`
	Bundle        skillset.ComposedBundle `json:"bundle"`
}

// SubmitInput is Door 3 (Write/Intake): caller pushes a task request, work result, or remediation payload
// and the harness internally classifies and routes it to the appropriate automation pipeline.
type SubmitInput struct {
	Kind          string         `json:"kind,omitempty"` // auto (default) | task | result | remediation | report
	SourceProject string         `json:"source_project,omitempty"`
	ProjectPath   string         `json:"project_path,omitempty"`
	Title         string         `json:"title,omitempty"`
	Body          string         `json:"body,omitempty"`
	Payload       map[string]any `json:"payload,omitempty"`
	Caller        string         `json:"caller,omitempty"`
}

// IntakeItem is the transport-neutral DTO for a persisted submission.
type IntakeItem struct {
	ID               string    `json:"id"`
	SourceProject    string    `json:"source_project"`
	Kind             string    `json:"kind"`
	RoutedPipeline   string    `json:"routed_pipeline"`
	Title            string    `json:"title"`
	Body             string    `json:"body"`
	PayloadJSON      string    `json:"payload_json,omitempty"`
	Caller           string    `json:"caller"`
	Status           string    `json:"status"`
	DispatchedTaskID string    `json:"dispatched_task_id,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// SubmitOutput confirms intake persistence and internal automation dispatch.
type SubmitOutput struct {
	Item             IntakeItem      `json:"item"`
	RoutingReason    string          `json:"routing_reason"`
	DispatchedTaskID string          `json:"dispatched_task_id,omitempty"`
	ForwardedReport  *FeedbackOutput `json:"forwarded_report,omitempty"`
	Summary          string          `json:"summary"`
}

// ReadInput is Door 4 (Lookup): single read-only entry point for reference docs, catalog, intake items, and reports.
type ReadInput struct {
	Kind    string `json:"kind"` // reference | catalog | intake | report
	Skill   string `json:"skill,omitempty"`
	File    string `json:"file,omitempty"`
	Channel string `json:"channel,omitempty"`
	Project string `json:"project,omitempty"`
	Target  string `json:"target,omitempty"` // cli | mcp | skill | harness | all
	Status  string `json:"status,omitempty"` // open | RECEIVED | ACCEPTED | DROPPED | all
	Limit   int    `json:"limit,omitempty"`
}

// ReadOutput returns the requested read-only resource.
type ReadOutput struct {
	Kind      string            `json:"kind"`
	Reference *ReferenceOutput  `json:"reference,omitempty"`
	Catalog   *skillset.Catalog `json:"catalog,omitempty"`
	Intakes   []IntakeItem      `json:"intakes,omitempty"`
	Reports   []FeedbackReport  `json:"reports,omitempty"`
	Summary   string            `json:"summary"`
}

// ReportInput is Door 5 (Frictionless Bug & Improvement Reporting):
// minimal required input is Message (or Symptom); target/category/severity are auto-classified internally.
type ReportInput struct {
	Message       string `json:"message,omitempty"`
	Symptom       string `json:"symptom,omitempty"` // alias for Message
	SourceProject string `json:"source_project,omitempty"`
	ProjectPath   string `json:"project_path,omitempty"`
	Target        string `json:"target,omitempty"` // auto (default) | cli | mcp | skill | harness
	CommandOrTool string `json:"command_or_tool,omitempty"`
	Severity      string `json:"severity,omitempty"` // auto (default) | high | medium | low
	Domain        string `json:"domain,omitempty"`
	Category      string `json:"category,omitempty"` // auto | bug | ux_friction | skill_gap | rule_conflict | guardrail_missing | feature_request
	BundleID      string `json:"bundle_id,omitempty"`
	Evidence      string `json:"evidence,omitempty"`
	Proposal      string `json:"proposal,omitempty"`
}

// TriageInput updates a stored report during periodic internal review (accept into backlog, drop, or link issue/PR).
type TriageInput struct {
	ID       string `json:"id"`
	Decision string `json:"decision"` // accept | drop | triaging | issue | pr | merged
	Note     string `json:"note,omitempty"`
	URL      string `json:"url,omitempty"`
}

// TriageOutput reports the updated report and any internal automation task created on acceptance.
type TriageOutput struct {
	Report           FeedbackReport `json:"report"`
	DispatchedTaskID string         `json:"dispatched_task_id,omitempty"`
	Summary          string         `json:"summary"`
}

// AutomationDispatcher connects external black-box intake/accepted reports into internal harness queues
// (e.g. SQLite orchestrator_tasks / QueueWorker) without coupling internal/capability to core/chat packages.
type AutomationDispatcher interface {
	DispatchIntake(ctx context.Context, item IntakeItem) (taskID string, err error)
}

// --- Core & Legacy-Compatible DTOs ---

// DeliverInput is the underlying deterministic skill delivery input.
type DeliverInput struct {
	Domain      string   `json:"domain"`
	Channel     string   `json:"channel,omitempty"`
	Project     string   `json:"project,omitempty"`
	ProjectPath string   `json:"project_path,omitempty"`
	ServiceType string   `json:"service_type,omitempty"`
	Stacks      []string `json:"stacks,omitempty"`
	Query       string   `json:"query,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	Detail      string   `json:"detail,omitempty"`
	MaxSkills   int      `json:"max_skills,omitempty"`
	Caller      string   `json:"caller,omitempty"`
}

// ReferenceInput requests an on-demand reference file under skills/<skill>/references/.
type ReferenceInput struct {
	Skill string `json:"skill"`
	File  string `json:"file"`
}

// ReferenceOutput returns the requested reference document content.
type ReferenceOutput struct {
	Skill   string `json:"skill"`
	File    string `json:"file"`
	Content string `json:"content"`
}

// VerifyInput is Door 2 (Check/Verify): triggers No-AI project checks (rd-project.yaml) and/or Stage 3 guidance.
type VerifyInput struct {
	Project       string   `json:"project,omitempty"`
	ProjectPath   string   `json:"project_path,omitempty"`
	Mode          string   `json:"mode,omitempty"` // fast | full | compliance | golden-a | golden-b | review
	CheckKeys     []string `json:"check_keys,omitempty"`
	RunChecks     *bool    `json:"run_checks,omitempty"`
	IncludeBundle *bool    `json:"include_bundle,omitempty"`
	Channel       string   `json:"channel,omitempty"`
	Stacks        []string `json:"stacks,omitempty"`
	Detail        string   `json:"detail,omitempty"`
	Caller        string   `json:"caller,omitempty"`
}

// VerifyOutput combines deterministic command results with optional Stage 3 verification guidance.
type VerifyOutput struct {
	ProjectID   string                   `json:"project_id,omitempty"`
	ProjectPath string                   `json:"project_path,omitempty"`
	Mode        string                   `json:"mode"`
	Passed      bool                     `json:"passed"`
	Summary     string                   `json:"summary"`
	Checks      *runner.CheckSuiteReport `json:"checks,omitempty"`
	Bundle      *skillset.ComposedBundle `json:"bundle,omitempty"`
}

// FeedbackInput submits a unidirectional improvement report (legacy alias for ReportInput).
type FeedbackInput struct {
	SourceProject string `json:"source_project"`
	BundleID      string `json:"bundle_id,omitempty"`
	Domain        string `json:"domain"`
	Category      string `json:"category,omitempty"`
	Symptom       string `json:"symptom"`
	Evidence      string `json:"evidence,omitempty"`
	Proposal      string `json:"proposal,omitempty"`
}

// FeedbackReport is the transport-neutral DTO for a report stored in the central inbox.
type FeedbackReport struct {
	ID            string    `json:"id"`
	Fingerprint   string    `json:"fingerprint"`
	SourceProject string    `json:"source_project"`
	BundleID      string    `json:"bundle_id,omitempty"`
	Target        string    `json:"target"`
	CommandOrTool string    `json:"command_or_tool,omitempty"`
	Severity      string    `json:"severity"`
	Domain        string    `json:"domain"`
	Category      string    `json:"category"`
	Symptom       string    `json:"symptom"`
	Evidence      string    `json:"evidence,omitempty"`
	Proposal      string    `json:"proposal,omitempty"`
	Status        string    `json:"status"`
	TriageNote    string    `json:"triage_note,omitempty"`
	IssueURL      string    `json:"issue_url,omitempty"`
	PRURL         string    `json:"pr_url,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// FeedbackOutput returns the persisted inbox report and a ready-to-review Issue/PR draft markdown body.
type FeedbackOutput struct {
	Report        FeedbackReport `json:"report"`
	Duplicate     bool           `json:"duplicate"`
	DraftMarkdown string         `json:"draft_markdown"`
}

// Service is the single black-box contract shared by HTTP, CLI, and MCP adapters.
type Service interface {
	// 5 Canonical Narrow Doors
	Guide(ctx context.Context, req GuideInput) (GuideOutput, error)
	Verify(ctx context.Context, req VerifyInput) (VerifyOutput, error)
	Submit(ctx context.Context, req SubmitInput) (SubmitOutput, error)
	Read(ctx context.Context, req ReadInput) (ReadOutput, error)
	Report(ctx context.Context, req ReportInput) (FeedbackOutput, error)
	TriageReport(ctx context.Context, req TriageInput) (TriageOutput, error)

	// Legacy-compatible methods (used internally and by /v1/capabilities/* aliases)
	Catalog(ctx context.Context, channel string) (skillset.Catalog, error)
	Deliver(ctx context.Context, req DeliverInput) (skillset.ComposedBundle, error)
	ReadReference(ctx context.Context, req ReferenceInput) (ReferenceOutput, error)
	ReportFeedback(ctx context.Context, req FeedbackInput) (FeedbackOutput, error)
	ListFeedback(ctx context.Context, status string, limit int) ([]FeedbackReport, error)
}
