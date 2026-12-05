package mcp

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
)

const (
	serverName    = "dev-automation-harness"
	serverVersion = "1.1.0"
)

type guideToolInput struct {
	Intent      string   `json:"intent,omitempty" jsonschema:"What you are designing, implementing, verifying, or evolving; the harness internally routes stage/domain from this"`
	Stage       string   `json:"stage,omitempty" jsonschema:"Optional stage hint: auto (default), design, dev, verify, or evolve"`
	Project     string   `json:"project,omitempty" jsonschema:"Target project name (optional; resolves rd-project.yaml profile automatically)"`
	ProjectPath string   `json:"project_path,omitempty" jsonschema:"Target project directory path (optional)"`
	ServiceType string   `json:"service_type,omitempty" jsonschema:"Service type hint (mobile-app|web-app|backend-api|cli|library)"`
	Stacks      []string `json:"stacks,omitempty" jsonschema:"Optional stack override list (e.g. go, rn, react, supabase, postgres)"`
	Mode        string   `json:"mode,omitempty" jsonschema:"Optional sub-mode (e.g. gate0, golden-a, golden-b)"`
	Channel     string   `json:"channel,omitempty" jsonschema:"Skill channel override (dev includes draft, prod restricts to official)"`
	Detail      string   `json:"detail,omitempty" jsonschema:"Detail level: compact (default) or full"`
	MaxSkills   int      `json:"max_skills,omitempty" jsonschema:"Optional max number of skills in composed bundle"`
}

type checkToolInput struct {
	Project       string   `json:"project,omitempty" jsonschema:"Target project name"`
	ProjectPath   string   `json:"project_path,omitempty" jsonschema:"Target project directory path (must stay inside allowed workspace)"`
	Mode          string   `json:"mode,omitempty" jsonschema:"Verify mode: fast (default), full, compliance, golden-a, golden-b, or review"`
	CheckKeys     []string `json:"check_keys,omitempty" jsonschema:"Optional override list of rd-project.yaml command keys to execute"`
	RunChecks     *bool    `json:"run_checks,omitempty" jsonschema:"Whether to execute deterministic No-AI commands from rd-project.yaml"`
	IncludeBundle *bool    `json:"include_bundle,omitempty" jsonschema:"Whether to include composed Stage 3 verification skill bundle"`
	Channel       string   `json:"channel,omitempty" jsonschema:"Skill channel override (dev|prod)"`
	Stacks        []string `json:"stacks,omitempty" jsonschema:"Optional stack override list"`
	Detail        string   `json:"detail,omitempty" jsonschema:"Detail level: compact (default) or full"`
}

type submitToolInput struct {
	Kind          string         `json:"kind,omitempty" jsonschema:"Submission kind: auto (default, harness classifies internally), task, result, remediation, or report"`
	SourceProject string         `json:"source_project,omitempty" jsonschema:"Originating project name"`
	ProjectPath   string         `json:"project_path,omitempty" jsonschema:"Originating project directory path (optional)"`
	Title         string         `json:"title,omitempty" jsonschema:"Short summary of the request, result, or remediation"`
	Body          string         `json:"body,omitempty" jsonschema:"Detailed context, result output, or work specification"`
	Payload       map[string]any `json:"payload,omitempty" jsonschema:"Optional structured JSON metadata/outcome payload"`
}

type readToolInput struct {
	Kind    string `json:"kind" jsonschema:"Resource to read: reference (skill reference file), catalog (available skills/stacks), intake (submitted tasks/results), or report (filed bug/improvement reports)"`
	Skill   string `json:"skill,omitempty" jsonschema:"Exact skill name (required when kind=reference)"`
	File    string `json:"file,omitempty" jsonschema:"Relative file under references/ (required when kind=reference)"`
	Channel string `json:"channel,omitempty" jsonschema:"Channel filter for kind=catalog (dev|prod)"`
	Project string `json:"project,omitempty" jsonschema:"Project filter for kind=intake"`
	Target  string `json:"target,omitempty" jsonschema:"Target filter for kind=report (cli|mcp|skill|harness|all)"`
	Status  string `json:"status,omitempty" jsonschema:"Status filter (open|RECEIVED|ACCEPTED|DROPPED|all)"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Maximum number of rows to return"`
}

type reportToolInput struct {
	Message       string `json:"message" jsonschema:"Short description of the CLI/MCP/skill bug, UX friction, or improvement idea (required)"`
	Target        string `json:"target,omitempty" jsonschema:"Target area: auto (default), cli, mcp, skill, or harness"`
	CommandOrTool string `json:"command_or_tool,omitempty" jsonschema:"CLI command or MCP tool where the issue occurred (e.g. 'rd-harness guide' or 'rd_check')"`
	SourceProject string `json:"source_project,omitempty" jsonschema:"Project where the friction was observed (optional)"`
	ProjectPath   string `json:"project_path,omitempty" jsonschema:"Project path for automatic project_id lookup (optional)"`
	Severity      string `json:"severity,omitempty" jsonschema:"Severity: auto (default), high, medium, or low"`
	Category      string `json:"category,omitempty" jsonschema:"Category: auto (default), bug, ux_friction, skill_gap, rule_conflict, guardrail_missing, or feature_request"`
	BundleID      string `json:"bundle_id,omitempty" jsonschema:"Optional bundle_id previously returned by rd_guide/rd_check"`
	Evidence      string `json:"evidence,omitempty" jsonschema:"Optional error output, command log, or trace"`
	Proposal      string `json:"proposal,omitempty" jsonschema:"Optional suggested fix or UX improvement"`
}

// NewServer constructs an official MCP server exposing the 5 narrow external doors
// (rd_guide, rd_check, rd_submit, rd_read, rd_report) backed purely by capability.Service.
func NewServer(svc capability.Service) *sdkmcp.Server {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "rd_guide",
		Description: "Door 1 (Read): Request skill guidance by intent/context. The harness internally decides stage (design/dev/verify/evolve) and branches by project profile and stacks.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in guideToolInput) (*sdkmcp.CallToolResult, capability.GuideOutput, error) {
		out, err := svc.Guide(ctx, capability.GuideInput{
			Intent:      in.Intent,
			Stage:       in.Stage,
			Project:     in.Project,
			ProjectPath: in.ProjectPath,
			ServiceType: in.ServiceType,
			Stacks:      in.Stacks,
			Mode:        in.Mode,
			Channel:     in.Channel,
			Detail:      in.Detail,
			MaxSkills:   in.MaxSkills,
			Caller:      "mcp:rd_guide",
		})
		if err != nil {
			return nil, capability.GuideOutput{}, err
		}
		header := fmt.Sprintf("> Routed internally to `%s` (%s)\n\n", out.RoutedDomain, out.RoutingReason)
		return textResult(header + out.Bundle.ComposedMarkdown), out, nil
	})

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "rd_check",
		Description: "Door 2 (Verify): Run deterministic No-AI project compliance/lint/test commands from rd-project.yaml and/or deliver Stage 3 verification playbook.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in checkToolInput) (*sdkmcp.CallToolResult, capability.VerifyOutput, error) {
		out, err := svc.Verify(ctx, capability.VerifyInput{
			Project:       in.Project,
			ProjectPath:   in.ProjectPath,
			Mode:          in.Mode,
			CheckKeys:     in.CheckKeys,
			RunChecks:     in.RunChecks,
			IncludeBundle: in.IncludeBundle,
			Channel:       in.Channel,
			Stacks:        in.Stacks,
			Detail:        in.Detail,
			Caller:        "mcp:rd_check",
		})
		if err != nil {
			return nil, capability.VerifyOutput{}, err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Check (%s): %s\n", out.Mode, out.Summary)
		if out.Checks != nil {
			for _, r := range out.Checks.Results {
				fmt.Fprintf(&b, "- [%s] %s (%dms)\n", r.Status, r.Key, r.DurationMs)
			}
		}
		if out.Bundle != nil {
			b.WriteString("\n")
			b.WriteString(out.Bundle.ComposedMarkdown)
		}
		return textResult(b.String()), out, nil
	})

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "rd_submit",
		Description: "Door 3 (Intake/Automation): Submit external work requests, execution results, or remediation payloads. The harness classifies and routes them internally into its automation/orchestrator pipelines.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in submitToolInput) (*sdkmcp.CallToolResult, capability.SubmitOutput, error) {
		out, err := svc.Submit(ctx, capability.SubmitInput{
			Kind:          in.Kind,
			SourceProject: in.SourceProject,
			ProjectPath:   in.ProjectPath,
			Title:         in.Title,
			Body:          in.Body,
			Payload:       in.Payload,
			Caller:        "mcp:rd_submit",
		})
		if err != nil {
			return nil, capability.SubmitOutput{}, err
		}
		return textResult(out.Summary), out, nil
	})

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "rd_read",
		Description: "Door 4 (Lookup): Read on-demand skill references (kind=reference), skill catalog (kind=catalog), submitted intake items (kind=intake), or filed reports (kind=report).",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in readToolInput) (*sdkmcp.CallToolResult, capability.ReadOutput, error) {
		out, err := svc.Read(ctx, capability.ReadInput{
			Kind:    in.Kind,
			Skill:   in.Skill,
			File:    in.File,
			Channel: in.Channel,
			Project: in.Project,
			Target:  in.Target,
			Status:  in.Status,
			Limit:   in.Limit,
		})
		if err != nil {
			return nil, capability.ReadOutput{}, err
		}
		return textResult(formatReadText(out)), out, nil
	})

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "rd_report",
		Description: "Door 5 (Feedback/Bug Report): Frictionless dedicated door to report CLI/MCP/skill bugs, usability issues, or improvement proposals into the central review inbox (never modifies central files directly).",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in reportToolInput) (*sdkmcp.CallToolResult, capability.FeedbackOutput, error) {
		out, err := svc.Report(ctx, capability.ReportInput{
			Message:       in.Message,
			Target:        in.Target,
			CommandOrTool: in.CommandOrTool,
			SourceProject: in.SourceProject,
			ProjectPath:   in.ProjectPath,
			Severity:      in.Severity,
			Category:      in.Category,
			BundleID:      in.BundleID,
			Evidence:      in.Evidence,
			Proposal:      in.Proposal,
		})
		if err != nil {
			return nil, capability.FeedbackOutput{}, err
		}
		return textResult(out.DraftMarkdown), out, nil
	})

	return srv
}

// NewHTTPHandler creates a Streamable HTTP MCP handler ready to be mounted at "/mcp" on protocol.Server.
func NewHTTPHandler(svc capability.Service) http.Handler {
	srv := NewServer(svc)
	return sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
		return srv
	}, &sdkmcp.StreamableHTTPOptions{
		SessionTimeout: 30 * time.Minute,
	})
}

// RunStdio serves the MCP protocol over standard input/output until ctx is canceled or EOF.
func RunStdio(ctx context.Context, svc capability.Service) error {
	srv := NewServer(svc)
	return srv.Run(ctx, &sdkmcp.StdioTransport{})
}

func textResult(text string) *sdkmcp.CallToolResult {
	return &sdkmcp.CallToolResult{
		Content: []sdkmcp.Content{
			&sdkmcp.TextContent{Text: text},
		},
	}
}

func formatReadText(out capability.ReadOutput) string {
	switch out.Kind {
	case "reference":
		if out.Reference != nil {
			return out.Reference.Content
		}
	case "catalog":
		if out.Catalog != nil {
			var b strings.Builder
			fmt.Fprintf(&b, "Catalog (channel=%s, total=%d, stacks=%v)\n", out.Catalog.Channel, out.Catalog.TotalSkills, out.Catalog.AvailableStacks)
			for _, sk := range out.Catalog.Skills {
				fmt.Fprintf(&b, "- %s [%s v%s] stages=%v scopes=%v refs=%d\n", sk.Name, sk.Status, sk.Version, sk.Stages, sk.Scopes, sk.ReferenceCount)
			}
			return b.String()
		}
	case "intake":
		if len(out.Intakes) == 0 {
			return "No intake items found."
		}
		var b strings.Builder
		for _, item := range out.Intakes {
			fmt.Fprintf(&b, "- %s [%s] (%s -> %s) %s\n", item.ID, item.Status, item.SourceProject, item.RoutedPipeline, item.Title)
		}
		return b.String()
	case "report":
		if len(out.Reports) == 0 {
			return "No reports found."
		}
		var b strings.Builder
		for _, r := range out.Reports {
			fmt.Fprintf(&b, "- %s [%s] (%s/%s/%s) %s\n", r.ID, r.Status, r.Target, r.Category, r.Severity, r.Symptom)
		}
		return b.String()
	}
	return out.Summary
}
