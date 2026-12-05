package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os/signal"
	"strings"
	"syscall"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/core"
	rdmcp "github.com/carlos-dev-yang/dev-automation/harness/internal/mcp"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

func buildLocalCapabilityService(cfg *config.HarnessConfig, st *store.Store) *capability.LocalService {
	if cfg.CentralRepoDir == "" {
		cfg.CentralRepoDir = detectCentralRepo()
	}
	return capability.NewLocalService(capability.Options{
		SkillsDir:      cfg.SkillsDir(),
		CentralRepoDir: cfg.CentralRepoDir,
		DefaultChannel: cfg.Protocol.SkillChannel,
		Store:          st,
		Dispatcher:     core.NewIntakeDispatcher(st),
		CheckTimeout:   cfg.StepTimeout(),
	})
}

func resolveCapabilityService(cfgPath, endpoint, token string, needStore bool) (capability.Service, func(), error) {
	ep := strings.TrimSpace(endpoint)
	if ep != "" {
		tok := strings.TrimSpace(token)
		if tok == "" {
			if cfg, err := config.LoadHarnessConfig(cfgPath); err == nil {
				tok = cfg.Protocol.AuthToken
			}
		}
		return protocol.NewHTTPClient(ep, tok), func() {}, nil
	}

	cfg, err := config.LoadHarnessConfig(cfgPath)
	if err != nil {
		return nil, nil, err
	}
	if cfg.CentralRepoDir == "" {
		cfg.CentralRepoDir = detectCentralRepo()
	}

	var st *store.Store
	cleanup := func() {}
	if needStore {
		opened, err := store.Open(cfg.DBPath())
		if err != nil {
			return nil, nil, err
		}
		st = opened
		cleanup = func() { _ = opened.Close() }
	}
	return buildLocalCapabilityService(cfg, st), cleanup, nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// --- 5 Canonical Narrow CLI Doors ---

// cmdGuide (Door 1): asks the harness for guidance by intent; internal router selects stage & stacks.
func cmdGuide(args []string) error {
	fs := flag.NewFlagSet("guide", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	intent := fs.String("intent", "", "task intent or question (positional args also accepted)")
	stage := fs.String("stage", "auto", "optional stage hint (auto|design|dev|verify|evolve)")
	channel := fs.String("channel", "", "skill channel override (dev|prod)")
	project := fs.String("project", "", "project name")
	projectPath := fs.String("project-path", "", "project directory path (reads rd-project.yaml profile)")
	serviceType := fs.String("service-type", "", "service type hint (mobile-app|web-app|backend-api|cli|library)")
	stacks := fs.String("stack", "", "comma-separated stack overrides (e.g. go,rn,supabase)")
	mode := fs.String("mode", "", "optional sub-mode (e.g. gate0, golden-a, golden-b)")
	detail := fs.String("detail", "compact", "detail level (compact|full)")
	maxSkills := fs.Int("max-skills", 0, "optional max skill count")
	jsonOut := fs.Bool("json", false, "output structured JSON")
	_ = fs.Parse(args)

	intentText := strings.TrimSpace(*intent)
	if intentText == "" && fs.NArg() > 0 {
		intentText = strings.Join(fs.Args(), " ")
	}

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.Guide(context.Background(), capability.GuideInput{
		Intent:      intentText,
		Stage:       *stage,
		Channel:     *channel,
		Project:     *project,
		ProjectPath: *projectPath,
		ServiceType: *serviceType,
		Stacks:      splitCSV(*stacks),
		Mode:        *mode,
		Detail:      *detail,
		MaxSkills:   *maxSkills,
		Caller:      "cli:guide",
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	fmt.Printf("Routed: %s (%s)\n\n%s", out.RoutedDomain, out.RoutingReason, out.Bundle.ComposedMarkdown)
	return nil
}

// cmdSubmit (Door 3): submits a task, execution result, or remediation payload into internal automation routing.
func cmdSubmit(args []string) error {
	fs := flag.NewFlagSet("submit", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	kind := fs.String("kind", "auto", "submission kind (auto|task|result|remediation|report)")
	project := fs.String("project", "", "source project name")
	projectPath := fs.String("project-path", "", "source project directory path")
	title := fs.String("title", "", "short title or summary")
	body := fs.String("body", "", "detailed payload text (positional args also accepted)")
	payloadRaw := fs.String("payload-json", "", "optional JSON object string attached to submission")
	jsonOut := fs.Bool("json", false, "output structured JSON")
	_ = fs.Parse(args)

	bodyText := strings.TrimSpace(*body)
	if bodyText == "" && fs.NArg() > 0 {
		bodyText = strings.Join(fs.Args(), " ")
	}
	var payload map[string]any
	if strings.TrimSpace(*payloadRaw) != "" {
		if err := json.Unmarshal([]byte(*payloadRaw), &payload); err != nil {
			return fmt.Errorf("invalid --payload-json: %w", err)
		}
	}

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.Submit(context.Background(), capability.SubmitInput{
		Kind:          *kind,
		SourceProject: *project,
		ProjectPath:   *projectPath,
		Title:         *title,
		Body:          bodyText,
		Payload:       payload,
		Caller:        "cli:submit",
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	fmt.Println(out.Summary)
	return nil
}

// cmdRead (Door 4): single read-only lookup door for references, catalog, intakes, and reports.
func cmdRead(args []string) error {
	fs := flag.NewFlagSet("read", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	kind := fs.String("kind", "", "resource kind (reference|catalog|intake|report)")
	skill := fs.String("skill", "", "skill name (for kind=reference)")
	file := fs.String("file", "", "relative file under references/ (for kind=reference)")
	channel := fs.String("channel", "", "channel filter (dev|prod, for kind=catalog)")
	project := fs.String("project", "", "project filter (for kind=intake)")
	target := fs.String("target", "", "target filter (cli|mcp|skill|harness|all, for kind=report)")
	status := fs.String("status", "", "status filter (open|RECEIVED|ACCEPTED|DROPPED|all)")
	limit := fs.Int("limit", 30, "maximum rows to return")
	jsonOut := fs.Bool("json", false, "output structured JSON")
	_ = fs.Parse(args)

	needStore := strings.EqualFold(*kind, "intake") || strings.EqualFold(*kind, "report") || strings.EqualFold(*kind, "reports")
	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, needStore)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.Read(context.Background(), capability.ReadInput{
		Kind:    *kind,
		Skill:   *skill,
		File:    *file,
		Channel: *channel,
		Project: *project,
		Target:  *target,
		Status:  *status,
		Limit:   *limit,
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	switch out.Kind {
	case "reference":
		if out.Reference != nil {
			fmt.Println(out.Reference.Content)
		}
	case "catalog":
		if out.Catalog != nil {
			fmt.Printf("Catalog (channel=%s, total=%d)\n", out.Catalog.Channel, out.Catalog.TotalSkills)
			fmt.Printf("Stacks:   %s\n", strings.Join(out.Catalog.AvailableStacks, ", "))
			fmt.Printf("Projects: %s\n\n", strings.Join(out.Catalog.AvailableProjects, ", "))
			for _, sk := range out.Catalog.Skills {
				fmt.Printf("- %-32s [%s v%s] stages=%v scopes=%v refs=%d\n", sk.Name, sk.Status, sk.Version, sk.Stages, sk.Scopes, sk.ReferenceCount)
			}
		}
	case "intake":
		if len(out.Intakes) == 0 {
			fmt.Println("No intake items found.")
		}
		for _, item := range out.Intakes {
			fmt.Printf("- %s [%s] (%s -> %s) %s\n", item.ID, item.Status, item.SourceProject, item.RoutedPipeline, item.Title)
		}
	case "report":
		if len(out.Reports) == 0 {
			fmt.Println("No reports found.")
		}
		for _, r := range out.Reports {
			fmt.Printf("- %s [%s] (%s/%s/%s) %s: %s\n", r.ID, r.Status, r.Target, r.Category, r.Severity, r.SourceProject, r.Symptom)
		}
	default:
		fmt.Println(out.Summary)
	}
	return nil
}

// cmdReport (Door 5): frictionless bug/UX/improvement report submission + periodic list & triage (accept/drop).
func cmdReport(args []string) error {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "list":
			return cmdReportList(args[1:])
		case "triage":
			return cmdReportTriage(args[1:])
		}
	}

	fs := flag.NewFlagSet("report", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	message := fs.String("message", "", "bug description, UX friction, or improvement idea (positional text also accepted)")
	target := fs.String("target", "auto", "target area (auto|cli|mcp|skill|harness)")
	cmdOrTool := fs.String("cmd", "", "CLI command or MCP tool where the issue occurred")
	project := fs.String("project", "", "source project name (optional)")
	projectPath := fs.String("project-path", "", "source project path (optional)")
	severity := fs.String("severity", "auto", "severity (auto|high|medium|low)")
	category := fs.String("category", "auto", "category (auto|bug|ux_friction|skill_gap|rule_conflict|guardrail_missing|feature_request)")
	bundleID := fs.String("bundle-id", "", "optional delivered bundle_id")
	evidence := fs.String("evidence", "", "supporting error output or log snippet")
	proposal := fs.String("proposal", "", "suggested fix or UX improvement")
	jsonOut := fs.Bool("json", false, "output structured JSON")
	_ = fs.Parse(args)

	msg := strings.TrimSpace(*message)
	if msg == "" && fs.NArg() > 0 {
		msg = strings.Join(fs.Args(), " ")
	}
	if msg == "" {
		return errors.New("usage: rd-harness report [flags] \"<bug or improvement message>\" | rd-harness report list | rd-harness report triage --id <id> --decision accept|drop")
	}

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.Report(context.Background(), capability.ReportInput{
		Message:       msg,
		Target:        *target,
		CommandOrTool: *cmdOrTool,
		SourceProject: *project,
		ProjectPath:   *projectPath,
		Severity:      *severity,
		Category:      *category,
		BundleID:      *bundleID,
		Evidence:      *evidence,
		Proposal:      *proposal,
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	stateNote := "recorded"
	if out.Duplicate {
		stateNote = "deduplicated (existing open report)"
	}
	fmt.Printf("Report %s [%s | target=%s | category=%s | severity=%s]\n\n%s",
		out.Report.ID, stateNote, out.Report.Target, out.Report.Category, out.Report.Severity, out.DraftMarkdown)
	return nil
}

func cmdReportList(args []string) error {
	fs := flag.NewFlagSet("report list", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	status := fs.String("status", "open", "status filter (open|RECEIVED|ACCEPTED|DROPPED|all)")
	target := fs.String("target", "", "target filter (cli|mcp|skill|harness|all)")
	limit := fs.Int("limit", 30, "maximum items")
	jsonOut := fs.Bool("json", false, "output structured JSON")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.Read(context.Background(), capability.ReadInput{
		Kind:   "report",
		Status: *status,
		Target: *target,
		Limit:  *limit,
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out.Reports)
	}
	if len(out.Reports) == 0 {
		fmt.Println("No reports found.")
		return nil
	}
	for _, r := range out.Reports {
		cmdPart := ""
		if r.CommandOrTool != "" {
			cmdPart = " cmd=" + r.CommandOrTool
		}
		fmt.Printf("- %s [%s | %s/%s | sev=%s%s] (%s) %s\n", r.ID, r.Status, r.Target, r.Category, r.Severity, cmdPart, r.SourceProject, r.Symptom)
	}
	return nil
}

func cmdReportTriage(args []string) error {
	fs := flag.NewFlagSet("report triage", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	id := fs.String("id", "", "report ID (required)")
	decision := fs.String("decision", "", "triage decision: accept|drop|triaging|issue|pr|merged (required)")
	note := fs.String("note", "", "triage reason or note")
	linkURL := fs.String("url", "", "optional GitHub Issue or PR URL")
	jsonOut := fs.Bool("json", false, "output structured JSON")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.TriageReport(context.Background(), capability.TriageInput{
		ID:       *id,
		Decision: *decision,
		Note:     *note,
		URL:      *linkURL,
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	fmt.Println(out.Summary)
	return nil
}

// --- Door 2 (`check` / legacy `verify`) & Legacy Compatibility Aliases ---

func cmdCatalog(args []string) error {
	fs := flag.NewFlagSet("catalog", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	channel := fs.String("channel", "", "skill channel (dev|prod)")
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, false)
	if err != nil {
		return err
	}
	defer cleanup()

	cat, err := svc.Catalog(context.Background(), *channel)
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(cat)
	}
	fmt.Printf("Catalog (channel=%s, total=%d)\n", cat.Channel, cat.TotalSkills)
	fmt.Printf("Stacks:   %s\n", strings.Join(cat.AvailableStacks, ", "))
	fmt.Printf("Projects: %s\n\n", strings.Join(cat.AvailableProjects, ", "))
	for _, sk := range cat.Skills {
		fmt.Printf("- %-32s [%s v%s] stages=%v scopes=%v refs=%d\n", sk.Name, sk.Status, sk.Version, sk.Stages, sk.Scopes, sk.ReferenceCount)
	}
	return nil
}

func cmdDeliver(args []string) error {
	fs := flag.NewFlagSet("deliver", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	domain := fs.String("domain", "dev", "orchestration domain (design|dev|verify|evolve)")
	channel := fs.String("channel", "", "skill channel (dev|prod; default from config)")
	project := fs.String("project", "", "project name")
	projectPath := fs.String("project-path", "", "project directory path (reads rd-project.yaml profile)")
	serviceType := fs.String("service-type", "", "service type (mobile-app|web-app|backend-api|cli|library)")
	stacks := fs.String("stack", "", "comma-separated stack names (e.g. go,rn,supabase)")
	query := fs.String("query", "", "task description or keywords for deterministic narrowing")
	mode := fs.String("mode", "", "optional mode (e.g. gate0, golden-a, golden-b)")
	detail := fs.String("detail", "compact", "detail level (compact|full)")
	maxSkills := fs.Int("max-skills", 0, "optional max skill count")
	jsonOut := fs.Bool("json", false, "output structured JSON bundle")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	bundle, err := svc.Deliver(context.Background(), capability.DeliverInput{
		Domain:      *domain,
		Channel:     *channel,
		Project:     *project,
		ProjectPath: *projectPath,
		ServiceType: *serviceType,
		Stacks:      splitCSV(*stacks),
		Query:       *query,
		Mode:        *mode,
		Detail:      *detail,
		MaxSkills:   *maxSkills,
		Caller:      "cli:deliver",
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(bundle)
	}
	fmt.Println(bundle.ComposedMarkdown)
	return nil
}

func cmdRef(args []string) error {
	fs := flag.NewFlagSet("ref", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	skill := fs.String("skill", "", "skill name")
	file := fs.String("file", "", "relative reference path (e.g. references/foo.md)")
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	if strings.TrimSpace(*skill) == "" || strings.TrimSpace(*file) == "" {
		return errors.New("usage: rd-harness read --kind reference --skill <name> --file <references/...> [--endpoint <url>] [--json]")
	}

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, false)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.ReadReference(context.Background(), capability.ReferenceInput{
		Skill: *skill,
		File:  *file,
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	fmt.Println(out.Content)
	return nil
}

func cmdVerify(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	project := fs.String("project", "", "project name")
	projectPath := fs.String("project-path", "", "project directory path")
	mode := fs.String("mode", "fast", "verify mode (fast|full|compliance|golden-a|golden-b|review)")
	checks := fs.String("checks", "", "comma-separated rd-project.yaml command keys override")
	noChecks := fs.Bool("no-checks", false, "skip running No-AI commands and only return verify skill bundle")
	noBundle := fs.Bool("no-bundle", false, "skip composing verify skill bundle and only run No-AI commands")
	channel := fs.String("channel", "", "skill channel (dev|prod)")
	stacks := fs.String("stack", "", "comma-separated stacks")
	detail := fs.String("detail", "compact", "detail level (compact|full)")
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	runChecks := !*noChecks
	includeBundle := !*noBundle
	out, err := svc.Verify(context.Background(), capability.VerifyInput{
		Project:       *project,
		ProjectPath:   *projectPath,
		Mode:          *mode,
		CheckKeys:     splitCSV(*checks),
		RunChecks:     &runChecks,
		IncludeBundle: &includeBundle,
		Channel:       *channel,
		Stacks:        splitCSV(*stacks),
		Detail:        *detail,
		Caller:        "cli:check",
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		if err := printJSON(out); err != nil {
			return err
		}
	} else {
		fmt.Printf("Check (%s): %s\n", out.Mode, out.Summary)
		if out.Checks != nil {
			for _, r := range out.Checks.Results {
				fmt.Printf("  - [%s] %s (%dms)\n", r.Status, r.Key, r.DurationMs)
			}
		}
		if out.Bundle != nil {
			fmt.Println()
			fmt.Println(out.Bundle.ComposedMarkdown)
		}
	}
	if !out.Passed {
		return errors.New("verification checks failed")
	}
	return nil
}

func cmdEvolve(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: rd-harness report [flags] \"<message>\" | rd-harness report list | rd-harness report triage")
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "report":
		return cmdEvolveReport(args[1:])
	case "list":
		return cmdEvolveList(args[1:])
	default:
		return fmt.Errorf("unknown evolve subcommand %q (expected report|list)", sub)
	}
}

func cmdEvolveReport(args []string) error {
	fs := flag.NewFlagSet("evolve report", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	project := fs.String("project", "", "source project name (required)")
	bundleID := fs.String("bundle-id", "", "optional delivered bundle_id")
	domain := fs.String("domain", "dev", "domain (design|dev|verify|evolve)")
	category := fs.String("category", "skill_gap", "category")
	symptom := fs.String("symptom", "", "observed problem or gap (required)")
	evidence := fs.String("evidence", "", "supporting log/diff snippet or file summary")
	proposal := fs.String("proposal", "", "proposed skill or guardrail improvement")
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	out, err := svc.ReportFeedback(context.Background(), capability.FeedbackInput{
		SourceProject: *project,
		BundleID:      *bundleID,
		Domain:        *domain,
		Category:      *category,
		Symptom:       *symptom,
		Evidence:      *evidence,
		Proposal:      *proposal,
	})
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(out)
	}
	statusNote := "created"
	if out.Duplicate {
		statusNote = "deduplicated (existing open report)"
	}
	fmt.Printf("Feedback %s [%s]: %s\n\n%s", out.Report.ID, statusNote, out.Report.Status, out.DraftMarkdown)
	return nil
}

func cmdEvolveList(args []string) error {
	fs := flag.NewFlagSet("evolve list", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "central harness HTTP endpoint (optional; defaults to local)")
	token := fs.String("token", "", "optional bearer token")
	status := fs.String("status", "", "filter by status")
	limit := fs.Int("limit", 30, "maximum items")
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	svc, cleanup, err := resolveCapabilityService(*cfgPath, *endpoint, *token, true)
	if err != nil {
		return err
	}
	defer cleanup()

	items, err := svc.ListFeedback(context.Background(), *status, *limit)
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(items)
	}
	if len(items) == 0 {
		fmt.Println("No feedback reports found.")
		return nil
	}
	for _, r := range items {
		fmt.Printf("- %s [%s] (%s / %s / %s) %s\n", r.ID, r.Status, r.SourceProject, r.Domain, r.Category, r.Symptom)
	}
	return nil
}

// cmdMCP runs the official MCP server over stdio, either proxying to a running central daemon (--endpoint)
// or operating directly against the local black-box capability service (--standalone / default when no endpoint).
func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config file path")
	endpoint := fs.String("endpoint", "", "proxy MCP tool calls to a running central rd-harness HTTP server (e.g. http://127.0.0.1:8787)")
	token := fs.String("token", "", "optional bearer token for central HTTP server")
	channel := fs.String("channel", "", "override default skill channel (dev|prod) in standalone mode")
	standalone := fs.Bool("standalone", false, "force local in-process black-box mode without connecting to HTTP daemon")
	_ = fs.Parse(args)

	targetEndpoint := strings.TrimSpace(*endpoint)
	if *standalone {
		targetEndpoint = ""
	}

	var (
		svc     capability.Service
		cleanup func()
		err     error
	)
	if targetEndpoint != "" {
		svc, cleanup, err = resolveCapabilityService(*cfgPath, targetEndpoint, *token, false)
	} else {
		cfg, cfgErr := config.LoadHarnessConfig(*cfgPath)
		if cfgErr != nil {
			return cfgErr
		}
		if strings.TrimSpace(*channel) != "" {
			cfg.Protocol.SkillChannel = strings.TrimSpace(*channel)
		}
		if cfg.CentralRepoDir == "" {
			cfg.CentralRepoDir = detectCentralRepo()
		}
		st, stErr := store.Open(cfg.DBPath())
		if stErr != nil {
			return stErr
		}
		cleanup = func() { _ = st.Close() }
		svc = buildLocalCapabilityService(cfg, st)
	}
	if err != nil {
		return err
	}
	defer cleanup()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return rdmcp.RunStdio(ctx, svc)
}
