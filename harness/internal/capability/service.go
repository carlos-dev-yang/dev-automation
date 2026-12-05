package capability

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/runner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

// LocalService implements the black-box capability Service directly over local skills, SQLite, and No-AI runner.
type LocalService struct {
	resolver       *skillset.Resolver
	store          *store.Store
	dispatcher     AutomationDispatcher
	defaultChannel skillset.Channel
	centralRepoDir string
	checkTimeout   time.Duration
}

// Options configures LocalService. Store and Dispatcher may be nil for standalone read-only skill delivery.
type Options struct {
	SkillsDir      string
	CentralRepoDir string
	DefaultChannel string
	Store          *store.Store
	Dispatcher     AutomationDispatcher
	CheckTimeout   time.Duration
}

// NewLocalService creates a black-box capability service backed by skillset.Repository and optional SQLite store.
func NewLocalService(opts Options) *LocalService {
	skillsDir := strings.TrimSpace(opts.SkillsDir)
	if skillsDir == "" && strings.TrimSpace(opts.CentralRepoDir) != "" {
		skillsDir = filepath.Join(opts.CentralRepoDir, "skills")
	}
	ch, err := skillset.NormalizeChannel(opts.DefaultChannel)
	if err != nil {
		ch = skillset.ChannelDev
	}
	timeout := opts.CheckTimeout
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	return &LocalService{
		resolver:       skillset.NewResolver(skillset.NewRepository(skillsDir)),
		store:          opts.Store,
		dispatcher:     opts.Dispatcher,
		defaultChannel: ch,
		centralRepoDir: strings.TrimSpace(opts.CentralRepoDir),
		checkTimeout:   timeout,
	}
}

// SetDispatcher attaches an internal automation dispatcher after initialization.
func (s *LocalService) SetDispatcher(d AutomationDispatcher) {
	s.dispatcher = d
}

// --- 5 Canonical Narrow Doors ---

// Guide (Door 1): internally classifies stage/domain from intent + mode + project profile and composes skills.
func (s *LocalService) Guide(ctx context.Context, req GuideInput) (GuideOutput, error) {
	intent := firstNonEmpty(req.Intent, req.Query)
	domain, reason, err := routeGuideIntent(req.Stage, req.Mode, intent)
	if err != nil {
		return GuideOutput{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	bundle, err := s.Deliver(ctx, DeliverInput{
		Domain:      string(domain),
		Channel:     req.Channel,
		Project:     req.Project,
		ProjectPath: req.ProjectPath,
		ServiceType: req.ServiceType,
		Stacks:      req.Stacks,
		Query:       intent,
		Mode:        req.Mode,
		Detail:      req.Detail,
		MaxSkills:   req.MaxSkills,
		Caller:      firstNonEmpty(req.Caller, "guide"),
	})
	if err != nil {
		return GuideOutput{}, err
	}
	return GuideOutput{
		RoutedDomain:  string(domain),
		RoutingReason: reason,
		Bundle:        bundle,
	}, nil
}

// Submit (Door 3): accepts external tasks, results, or remediation payloads and routes them internally.
func (s *LocalService) Submit(ctx context.Context, req SubmitInput) (SubmitOutput, error) {
	if s.store == nil {
		return SubmitOutput{}, ErrStoreUnavailable
	}
	title := strings.TrimSpace(req.Title)
	body := strings.TrimSpace(req.Body)
	if title == "" && body == "" && len(req.Payload) == 0 {
		return SubmitOutput{}, fmt.Errorf("%w: title, body, or payload is required", ErrInvalidInput)
	}
	if title == "" {
		title = truncateTitle(body, 80)
		if title == "" {
			title = "external-submission"
		}
	}

	projID, _, _ := s.resolveProjectProfile(ctx, req.SourceProject, req.ProjectPath)
	if projID == "" {
		projID = "external"
	}

	resolvedKind, pipeline, reason := classifySubmitKind(req.Kind, title, body, req.Payload)

	var forwarded *FeedbackOutput
	if resolvedKind == "report" {
		fb, err := s.Report(ctx, ReportInput{
			Message:       firstNonEmpty(body, title),
			SourceProject: projID,
			ProjectPath:   req.ProjectPath,
		})
		if err != nil {
			return SubmitOutput{}, err
		}
		forwarded = &fb
	}

	payloadJSON := "{}"
	if len(req.Payload) > 0 {
		if raw, err := json.Marshal(req.Payload); err == nil {
			payloadJSON = string(raw)
		}
	}

	caller := firstNonEmpty(req.Caller, "submit")
	saved, err := s.store.CreateIntakeItem(ctx, store.IntakeItem{
		ID:             newPrefixedID("in"),
		SourceProject:  projID,
		Kind:           resolvedKind,
		RoutedPipeline: pipeline,
		Title:          title,
		Body:           body,
		PayloadJSON:    payloadJSON,
		Caller:         caller,
		Status:         store.IntakeQueued,
	})
	if err != nil {
		return SubmitOutput{}, err
	}

	dto := toIntakeDTO(*saved)
	var dispatchedTaskID string
	if s.dispatcher != nil && (resolvedKind == "task" || resolvedKind == "remediation") {
		if taskID, dErr := s.dispatcher.DispatchIntake(ctx, dto); dErr == nil && taskID != "" {
			dispatchedTaskID = taskID
			_ = s.store.UpdateIntakeDispatch(ctx, dto.ID, store.IntakeDispatched, taskID)
			dto.Status = string(store.IntakeDispatched)
			dto.DispatchedTaskID = taskID
		}
	}

	summary := fmt.Sprintf("Intake %s routed to %s (%s)", dto.ID, dto.RoutedPipeline, reason)
	if dispatchedTaskID != "" {
		summary += fmt.Sprintf(" -> orchestrator task %s", dispatchedTaskID)
	}
	return SubmitOutput{
		Item:             dto,
		RoutingReason:    reason,
		DispatchedTaskID: dispatchedTaskID,
		ForwardedReport:  forwarded,
		Summary:          summary,
	}, nil
}

// Read (Door 4): single read-only lookup door for references, catalog, intake queue, and reports.
func (s *LocalService) Read(ctx context.Context, req ReadInput) (ReadOutput, error) {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		if strings.TrimSpace(req.Skill) != "" && strings.TrimSpace(req.File) != "" {
			kind = "reference"
		} else {
			kind = "catalog"
		}
	}

	switch kind {
	case "reference", "ref":
		out, err := s.ReadReference(ctx, ReferenceInput{Skill: req.Skill, File: req.File})
		if err != nil {
			return ReadOutput{}, err
		}
		return ReadOutput{
			Kind:      "reference",
			Reference: &out,
			Summary:   fmt.Sprintf("Loaded reference %s/%s (%d bytes)", out.Skill, out.File, len(out.Content)),
		}, nil
	case "catalog":
		cat, err := s.Catalog(ctx, req.Channel)
		if err != nil {
			return ReadOutput{}, err
		}
		return ReadOutput{
			Kind:    "catalog",
			Catalog: &cat,
			Summary: fmt.Sprintf("Catalog channel=%s total_skills=%d", cat.Channel, cat.TotalSkills),
		}, nil
	case "intake", "submit":
		if s.store == nil {
			return ReadOutput{}, ErrStoreUnavailable
		}
		rows, err := s.store.ListIntakeItems(ctx, req.Project, req.Status, req.Limit)
		if err != nil {
			return ReadOutput{}, err
		}
		items := make([]IntakeItem, 0, len(rows))
		for _, r := range rows {
			items = append(items, toIntakeDTO(r))
		}
		return ReadOutput{
			Kind:    "intake",
			Intakes: items,
			Summary: fmt.Sprintf("Found %d intake item(s)", len(items)),
		}, nil
	case "report", "reports", "feedback":
		if s.store == nil {
			return ReadOutput{}, ErrStoreUnavailable
		}
		rows, err := s.store.ListFeedbackReportsFiltered(ctx, req.Status, req.Target, req.Limit)
		if err != nil {
			return ReadOutput{}, err
		}
		items := make([]FeedbackReport, 0, len(rows))
		for _, r := range rows {
			items = append(items, toFeedbackDTO(r))
		}
		return ReadOutput{
			Kind:    "report",
			Reports: items,
			Summary: fmt.Sprintf("Found %d report(s)", len(items)),
		}, nil
	default:
		return ReadOutput{}, fmt.Errorf("%w: invalid read kind %q (expected reference|catalog|intake|report)", ErrInvalidInput, req.Kind)
	}
}

// Report (Door 5): frictionless external bug, CLI/MCP UX friction, or skill/harness improvement reporting.
// Writes strictly append-only to SQLite feedback_reports and never mutates skills/.
func (s *LocalService) Report(ctx context.Context, req ReportInput) (FeedbackOutput, error) {
	if s.store == nil {
		return FeedbackOutput{}, ErrStoreUnavailable
	}
	msg := strings.TrimSpace(firstNonEmpty(req.Message, req.Symptom))
	if msg == "" {
		return FeedbackOutput{}, fmt.Errorf("%w: message (or symptom) is required", ErrInvalidInput)
	}

	projID, _, _ := s.resolveProjectProfile(ctx, req.SourceProject, req.ProjectPath)
	if projID == "" {
		projID = "external"
	}

	target, category, severity, domain := classifyReport(req)
	switch target {
	case "cli", "mcp", "skill", "harness":
	default:
		return FeedbackOutput{}, fmt.Errorf("%w: invalid target %q (expected cli|mcp|skill|harness|auto)", ErrInvalidInput, req.Target)
	}
	switch category {
	case "bug", "ux_friction", "skill_gap", "rule_conflict", "guardrail_missing", "harness_bug", "feature_request":
	default:
		return FeedbackOutput{}, fmt.Errorf("%w: invalid category %q", ErrInvalidInput, req.Category)
	}
	switch severity {
	case "high", "medium", "low":
	default:
		return FeedbackOutput{}, fmt.Errorf("%w: invalid severity %q (expected high|medium|low|auto)", ErrInvalidInput, req.Severity)
	}
	if _, err := skillset.NormalizeDomain(domain); err != nil {
		domain = string(skillset.DomainDev)
	}

	fp := feedbackFingerprint(projID, target, category, msg)
	rep := store.FeedbackReport{
		ID:            newPrefixedID("fb"),
		Fingerprint:   fp,
		SourceProject: projID,
		BundleID:      strings.TrimSpace(req.BundleID),
		Target:        target,
		CommandOrTool: strings.TrimSpace(req.CommandOrTool),
		Severity:      severity,
		Domain:        domain,
		Category:      category,
		Symptom:       msg,
		Evidence:      strings.TrimSpace(req.Evidence),
		Proposal:      strings.TrimSpace(req.Proposal),
		Status:        store.FeedbackReceived,
	}

	saved, created, err := s.store.CreateFeedbackReport(ctx, rep)
	if err != nil {
		return FeedbackOutput{}, err
	}
	dto := toFeedbackDTO(*saved)
	return FeedbackOutput{
		Report:        dto,
		Duplicate:     !created,
		DraftMarkdown: FormatFeedbackIssueMarkdown(dto),
	}, nil
}

// TriageReport lets central operators or the chat/orchestrator module periodically accept or drop reports.
func (s *LocalService) TriageReport(ctx context.Context, req TriageInput) (TriageOutput, error) {
	if s.store == nil {
		return TriageOutput{}, ErrStoreUnavailable
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return TriageOutput{}, fmt.Errorf("%w: report id is required", ErrInvalidInput)
	}

	var (
		nextStatus store.FeedbackStatus
		issueURL   string
		prURL      string
	)
	dec := strings.ToLower(strings.TrimSpace(req.Decision))
	switch dec {
	case "accept", "accepted":
		nextStatus = store.FeedbackAccepted
	case "drop", "dropped", "reject", "rejected":
		nextStatus = store.FeedbackDropped
	case "triaging", "triage":
		nextStatus = store.FeedbackTriaging
	case "issue", "issue_created":
		nextStatus = store.FeedbackIssueCreated
		issueURL = req.URL
	case "pr", "pr_created":
		nextStatus = store.FeedbackPRCreated
		prURL = req.URL
	case "merged", "done":
		nextStatus = store.FeedbackMerged
	default:
		return TriageOutput{}, fmt.Errorf("%w: invalid triage decision %q (expected accept|drop|triaging|issue|pr|merged)", ErrInvalidInput, req.Decision)
	}

	updated, err := s.store.UpdateFeedbackReportTriage(ctx, id, nextStatus, req.Note, issueURL, prURL)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return TriageOutput{}, fmt.Errorf("%w: %s", ErrReportNotFound, id)
		}
		return TriageOutput{}, err
	}

	dto := toFeedbackDTO(*updated)
	var dispatchedTaskID string
	if nextStatus == store.FeedbackAccepted && s.dispatcher != nil {
		item := IntakeItem{
			ID:             dto.ID,
			SourceProject:  "dev-automation",
			Kind:           "task",
			RoutedPipeline: "report-accepted-improvement",
			Title:          fmt.Sprintf("[Report %s/%s] %s", dto.Target, dto.Category, truncateTitle(dto.Symptom, 64)),
			Body:           FormatFeedbackIssueMarkdown(dto),
			Caller:         "report-triage",
			Status:         string(store.IntakeQueued),
		}
		if taskID, dErr := s.dispatcher.DispatchIntake(ctx, item); dErr == nil {
			dispatchedTaskID = taskID
		}
	}

	summary := fmt.Sprintf("Report %s updated to %s", dto.ID, dto.Status)
	if dispatchedTaskID != "" {
		summary += fmt.Sprintf(" -> enqueued improvement task %s", dispatchedTaskID)
	}
	return TriageOutput{
		Report:           dto,
		DispatchedTaskID: dispatchedTaskID,
		Summary:          summary,
	}, nil
}

// --- Core & Legacy-Compatible Methods ---

func (s *LocalService) Catalog(_ context.Context, channel string) (skillset.Catalog, error) {
	ch := s.resolveChannel(channel, "")
	return s.resolver.Catalog(ch)
}

func (s *LocalService) Deliver(ctx context.Context, req DeliverInput) (skillset.ComposedBundle, error) {
	domain, err := skillset.NormalizeDomain(req.Domain)
	if err != nil {
		return skillset.ComposedBundle{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	projID, _, pc := s.resolveProjectProfile(ctx, req.Project, req.ProjectPath)
	stacks := req.Stacks
	serviceType := strings.TrimSpace(req.ServiceType)
	profileChannel := ""
	if pc != nil {
		if len(stacks) == 0 && len(pc.Profile.Stacks) > 0 {
			stacks = pc.Profile.Stacks
		}
		if serviceType == "" && pc.Profile.ServiceType != "" {
			serviceType = pc.Profile.ServiceType
		}
		profileChannel = pc.Profile.Channel
	}

	ch := s.resolveChannel(req.Channel, profileChannel)
	if req.Channel != "" {
		if _, err := skillset.NormalizeChannel(req.Channel); err != nil {
			return skillset.ComposedBundle{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
	}

	detail, err := skillset.NormalizeDetailLevel(req.Detail)
	if err != nil {
		return skillset.ComposedBundle{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	bundle, err := s.resolver.Deliver(skillset.DeliverRequest{
		Domain:      domain,
		Channel:     ch,
		Project:     projID,
		ServiceType: serviceType,
		Stacks:      stacks,
		Query:       req.Query,
		Mode:        req.Mode,
		Detail:      detail,
		MaxSkills:   req.MaxSkills,
	})
	if err != nil {
		return skillset.ComposedBundle{}, err
	}

	if s.store != nil {
		appliedNames := make([]string, 0, len(bundle.SkillsApplied))
		for _, a := range bundle.SkillsApplied {
			appliedNames = append(appliedNames, a.Name)
		}
		caller := strings.TrimSpace(req.Caller)
		if caller == "" {
			caller = "unknown"
		}
		_ = s.store.RecordDeliveryLog(ctx, store.DeliveryLog{
			BundleID:  bundle.BundleID,
			Domain:    string(bundle.Domain),
			Channel:   string(bundle.Channel),
			Project:   bundle.ResolvedContext.Project,
			Stacks:    bundle.ResolvedContext.Stacks,
			Skills:    appliedNames,
			Caller:    caller,
			CreatedAt: bundle.ResolvedAt,
		})
	}
	return bundle, nil
}

func (s *LocalService) ReadReference(_ context.Context, req ReferenceInput) (ReferenceOutput, error) {
	content, err := s.resolver.Repository().ReadReference(req.Skill, req.File)
	if err != nil {
		if errors.Is(err, skillset.ErrInvalidReferencePath) {
			return ReferenceOutput{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
		return ReferenceOutput{}, err
	}
	return ReferenceOutput{
		Skill:   strings.TrimSpace(req.Skill),
		File:    strings.TrimSpace(req.File),
		Content: content,
	}, nil
}

func (s *LocalService) Verify(ctx context.Context, req VerifyInput) (VerifyOutput, error) {
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "fast"
	}

	projID, projPath, pc := s.resolveProjectProfile(ctx, req.Project, req.ProjectPath)
	runChecks := projPath != ""
	if req.RunChecks != nil {
		runChecks = *req.RunChecks
	}
	includeBundle := true
	if req.IncludeBundle != nil {
		includeBundle = *req.IncludeBundle
	}

	out := VerifyOutput{
		ProjectID:   projID,
		ProjectPath: projPath,
		Mode:        mode,
		Passed:      true,
	}

	if runChecks {
		if projPath == "" {
			return VerifyOutput{}, fmt.Errorf("%w: project or project_path is required when run_checks=true", ErrInvalidInput)
		}
		if err := s.validateProjectPathBoundary(ctx, projPath); err != nil {
			return VerifyOutput{}, err
		}
		if pc == nil {
			loaded, _, err := config.LoadProjectConfig(projPath)
			if err != nil {
				return VerifyOutput{}, fmt.Errorf("load project config: %w", err)
			}
			pc = loaded
			if out.ProjectID == "" {
				out.ProjectID = pc.ProjectID
			}
		}
		keys := resolveVerifyCheckKeys(mode, req.CheckKeys)
		report := runner.RunChecks(ctx, projPath, pc, keys, s.checkTimeout)
		out.Checks = &report
		out.Passed = report.AllPassed
	}

	if includeBundle {
		stacks := req.Stacks
		profileChannel := ""
		if pc != nil {
			if len(stacks) == 0 && len(pc.Profile.Stacks) > 0 {
				stacks = pc.Profile.Stacks
			}
			profileChannel = pc.Profile.Channel
		}
		bundleMode := ""
		if mode == "golden-a" || mode == "golden-b" || mode == "review" {
			bundleMode = mode
		}
		bundle, err := s.Deliver(ctx, DeliverInput{
			Domain:      string(skillset.DomainVerify),
			Channel:     firstNonEmpty(req.Channel, profileChannel),
			Project:     out.ProjectID,
			ProjectPath: projPath,
			Stacks:      stacks,
			Mode:        bundleMode,
			Detail:      req.Detail,
			Caller:      firstNonEmpty(req.Caller, "check"),
		})
		if err != nil {
			return VerifyOutput{}, err
		}
		out.Bundle = &bundle
	}

	out.Summary = buildVerifySummary(out)

	// Record failing deterministic checks into internal intake for observability/automation routing.
	if !out.Passed && out.Checks != nil && s.store != nil {
		payloadRaw, _ := json.Marshal(out.Checks)
		_, _ = s.store.CreateIntakeItem(ctx, store.IntakeItem{
			ID:             newPrefixedID("in"),
			SourceProject:  firstNonEmpty(out.ProjectID, "external"),
			Kind:           "result",
			RoutedPipeline: "check-failure-intake",
			Title:          fmt.Sprintf("Verify failed (%s): %s", out.Mode, out.Summary),
			Body:           out.Summary,
			PayloadJSON:    string(payloadRaw),
			Caller:         firstNonEmpty(req.Caller, "check"),
			Status:         store.IntakeQueued,
		})
	}
	return out, nil
}

func (s *LocalService) ReportFeedback(ctx context.Context, req FeedbackInput) (FeedbackOutput, error) {
	if strings.TrimSpace(req.SourceProject) == "" || strings.TrimSpace(req.Symptom) == "" {
		return FeedbackOutput{}, fmt.Errorf("%w: source_project and symptom are required", ErrInvalidInput)
	}
	return s.Report(ctx, ReportInput{
		Message:       req.Symptom,
		SourceProject: req.SourceProject,
		BundleID:      req.BundleID,
		Domain:        req.Domain,
		Category:      firstNonEmpty(req.Category, "skill_gap"),
		Target:        "skill",
		Evidence:      req.Evidence,
		Proposal:      req.Proposal,
	})
}

func (s *LocalService) ListFeedback(ctx context.Context, status string, limit int) ([]FeedbackReport, error) {
	if s.store == nil {
		return nil, ErrStoreUnavailable
	}
	rows, err := s.store.ListFeedbackReports(ctx, status, limit)
	if err != nil {
		return nil, err
	}
	out := make([]FeedbackReport, 0, len(rows))
	for _, r := range rows {
		out = append(out, toFeedbackDTO(r))
	}
	return out, nil
}

func toFeedbackDTO(r store.FeedbackReport) FeedbackReport {
	return FeedbackReport{
		ID:            r.ID,
		Fingerprint:   r.Fingerprint,
		SourceProject: r.SourceProject,
		BundleID:      r.BundleID,
		Target:        r.Target,
		CommandOrTool: r.CommandOrTool,
		Severity:      r.Severity,
		Domain:        r.Domain,
		Category:      r.Category,
		Symptom:       r.Symptom,
		Evidence:      r.Evidence,
		Proposal:      r.Proposal,
		Status:        string(r.Status),
		TriageNote:    r.TriageNote,
		IssueURL:      r.IssueURL,
		PRURL:         r.PRURL,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func toIntakeDTO(r store.IntakeItem) IntakeItem {
	return IntakeItem{
		ID:               r.ID,
		SourceProject:    r.SourceProject,
		Kind:             r.Kind,
		RoutedPipeline:   r.RoutedPipeline,
		Title:            r.Title,
		Body:             r.Body,
		PayloadJSON:      r.PayloadJSON,
		Caller:           r.Caller,
		Status:           string(r.Status),
		DispatchedTaskID: r.DispatchedTaskID,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

// FormatFeedbackIssueMarkdown renders a standardized Issue/Draft PR body for central dev-automation governance.
func FormatFeedbackIssueMarkdown(rep FeedbackReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## [%s/%s] %s (%s)\n\n", strings.ToUpper(rep.Target), strings.ToUpper(rep.Category), rep.SourceProject, rep.Severity)
	fmt.Fprintf(&b, "- **Report ID**: `%s`\n", rep.ID)
	fmt.Fprintf(&b, "- **Source Project**: `%s`\n", rep.SourceProject)
	if rep.CommandOrTool != "" {
		fmt.Fprintf(&b, "- **Command / Tool**: `%s`\n", rep.CommandOrTool)
	}
	if rep.BundleID != "" {
		fmt.Fprintf(&b, "- **Delivered Bundle ID**: `%s`\n", rep.BundleID)
	}
	fmt.Fprintf(&b, "- **Target**: `%s` | **Domain**: `%s` | **Severity**: `%s` | **Status**: `%s`\n\n", rep.Target, rep.Domain, rep.Severity, rep.Status)

	b.WriteString("### Symptom / Feedback\n")
	b.WriteString(rep.Symptom + "\n\n")

	if rep.Evidence != "" {
		b.WriteString("### Evidence\n")
		b.WriteString("```text\n" + rep.Evidence + "\n```\n\n")
	}
	if rep.Proposal != "" {
		b.WriteString("### Proposed Improvement\n")
		b.WriteString(rep.Proposal + "\n\n")
	}
	if rep.TriageNote != "" {
		b.WriteString("### Triage Note\n")
		b.WriteString(rep.TriageNote + "\n\n")
	}
	b.WriteString("### Central Review Checklist\n")
	b.WriteString("- [ ] Decide: Accept into improvement backlog (`accept`) or Drop (`drop`)\n")
	b.WriteString("- [ ] If skill change: apply Clean Rewrite (`D-04`) and run `node scripts/validate-skills.mjs`\n")
	b.WriteString("- [ ] If CLI/MCP change: run `bash scripts/verify-go.sh full`\n")
	return b.String()
}

func (s *LocalService) resolveChannel(explicit, profile string) skillset.Channel {
	for _, raw := range []string{explicit, profile} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if ch, err := skillset.NormalizeChannel(raw); err == nil {
			return ch
		}
	}
	return s.defaultChannel
}

func (s *LocalService) resolveProjectProfile(ctx context.Context, project, projectPath string) (string, string, *config.ProjectConfig) {
	projID := strings.TrimSpace(project)
	resolvedPath := strings.TrimSpace(projectPath)

	if resolvedPath == "" && projID != "" {
		if s.store != nil {
			if p, err := s.store.GetProjectByName(ctx, projID); err == nil && p != nil {
				resolvedPath = p.RootPath
			}
		}
		if resolvedPath == "" && s.centralRepoDir != "" {
			if projID == filepath.Base(s.centralRepoDir) {
				resolvedPath = s.centralRepoDir
			} else {
				candidate := filepath.Join(filepath.Dir(s.centralRepoDir), projID)
				if st, err := os.Stat(candidate); err == nil && st.IsDir() {
					resolvedPath = candidate
				}
			}
		}
	}

	if resolvedPath == "" {
		return projID, "", nil
	}
	absPath, err := filepath.Abs(resolvedPath)
	if err != nil {
		return projID, resolvedPath, nil
	}
	pc, _, err := config.LoadProjectConfig(absPath)
	if err != nil {
		return projID, absPath, nil
	}
	if projID == "" {
		projID = pc.ProjectID
	}
	return projID, absPath, pc
}

func (s *LocalService) validateProjectPathBoundary(ctx context.Context, projectPath string) error {
	absTarget, err := filepath.Abs(projectPath)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return fmt.Errorf("%w: project_path not accessible: %w", ErrInvalidInput, err)
	}

	if s.store != nil {
		projects, err := s.store.ListProjects(ctx)
		if err == nil {
			for _, p := range projects {
				if realReg, err := filepath.EvalSymlinks(p.RootPath); err == nil && realReg == realTarget {
					return nil
				}
			}
		}
	}

	if s.centralRepoDir != "" {
		parent := filepath.Dir(s.centralRepoDir)
		if realParent, err := filepath.EvalSymlinks(parent); err == nil {
			rel, err := filepath.Rel(realParent, realTarget)
			if err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
				return nil
			}
		}
		if realCentral, err := filepath.EvalSymlinks(s.centralRepoDir); err == nil && realCentral == realTarget {
			return nil
		}
	}

	return fmt.Errorf("%w: %s", ErrProjectOutsideAllowed, absTarget)
}

func resolveVerifyCheckKeys(mode string, explicit []string) []string {
	if len(explicit) > 0 {
		return explicit
	}
	switch mode {
	case "fast":
		return []string{"static_check", "test"}
	case "compliance":
		return []string{"status", "static_check"}
	case "full", "golden-a":
		return []string{"static_check", "test", "build_check"}
	default:
		return []string{"static_check", "test"}
	}
}

func buildVerifySummary(out VerifyOutput) string {
	var parts []string
	if out.Checks != nil {
		passCount, failCount, openCount := 0, 0, 0
		for _, r := range out.Checks.Results {
			switch r.Status {
			case "PASS":
				passCount++
			case "FAIL":
				failCount++
			default:
				openCount++
			}
		}
		statusWord := "PASS"
		if !out.Checks.AllPassed {
			statusWord = "FAIL"
		}
		parts = append(parts, fmt.Sprintf("checks=%s (pass=%d, fail=%d, open=%d)", statusWord, passCount, failCount, openCount))
	}
	if out.Bundle != nil {
		parts = append(parts, fmt.Sprintf("verify_skills=%d (bundle=%s)", len(out.Bundle.SkillsApplied), out.Bundle.BundleID))
	}
	if len(parts) == 0 {
		return "no checks or skill bundle requested"
	}
	return strings.Join(parts, " | ")
}

func feedbackFingerprint(project, target, category, symptom string) string {
	norm := strings.ToLower(strings.Join(strings.Fields(symptom), " "))
	h := sha256.Sum256([]byte(project + "|" + target + "|" + category + "|" + norm))
	return hex.EncodeToString(h[:12])
}

func newPrefixedID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s_%s_%s", prefix, time.Now().UTC().Format("20060102_150405"), hex.EncodeToString(b[:]))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncateTitle(s string, maxRunes int) string {
	firstLine := strings.TrimSpace(strings.Split(s, "\n")[0])
	r := []rune(firstLine)
	if len(r) <= maxRunes {
		return firstLine
	}
	return string(r[:maxRunes]) + "..."
}
