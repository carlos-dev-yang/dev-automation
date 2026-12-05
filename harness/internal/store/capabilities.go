package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// FeedbackStatus tracks the lifecycle of an external bug/improvement report in the central inbox.
type FeedbackStatus string

const (
	FeedbackReceived     FeedbackStatus = "RECEIVED"
	FeedbackTriaging     FeedbackStatus = "TRIAGING"
	FeedbackAccepted     FeedbackStatus = "ACCEPTED"
	FeedbackIssueCreated FeedbackStatus = "ISSUE_CREATED"
	FeedbackPRCreated    FeedbackStatus = "PR_CREATED"
	FeedbackMerged       FeedbackStatus = "MERGED"
	FeedbackDropped      FeedbackStatus = "DROPPED"
	FeedbackRejected     FeedbackStatus = "REJECTED"
)

// IntakeStatus tracks the lifecycle of an external submission routed into internal automation.
type IntakeStatus string

const (
	IntakeQueued     IntakeStatus = "QUEUED"
	IntakeDispatched IntakeStatus = "DISPATCHED"
	IntakeCompleted  IntakeStatus = "COMPLETED"
	IntakeDropped    IntakeStatus = "DROPPED"
)

// DeliveryLog records each external skill bundle delivery for provenance and observability.
type DeliveryLog struct {
	ID        int64     `json:"id"`
	BundleID  string    `json:"bundle_id"`
	Domain    string    `json:"domain"`
	Channel   string    `json:"channel"`
	Project   string    `json:"project"`
	Stacks    []string  `json:"stacks,omitempty"`
	Skills    []string  `json:"skills,omitempty"`
	Caller    string    `json:"caller"`
	CreatedAt time.Time `json:"created_at"`
}

// FeedbackReport is an append-only bug/friction/improvement report submitted via CLI/MCP/external callers.
type FeedbackReport struct {
	ID            string         `json:"id"`
	Fingerprint   string         `json:"fingerprint"`
	SourceProject string         `json:"source_project"`
	BundleID      string         `json:"bundle_id,omitempty"`
	Target        string         `json:"target"` // cli | mcp | skill | harness
	CommandOrTool string         `json:"command_or_tool,omitempty"`
	Severity      string         `json:"severity"` // high | medium | low
	Domain        string         `json:"domain"`
	Category      string         `json:"category"` // bug | ux_friction | skill_gap | rule_conflict | guardrail_missing | feature_request
	Symptom       string         `json:"symptom"`
	Evidence      string         `json:"evidence,omitempty"`
	Proposal      string         `json:"proposal,omitempty"`
	Status        FeedbackStatus `json:"status"`
	TriageNote    string         `json:"triage_note,omitempty"`
	IssueURL      string         `json:"issue_url,omitempty"`
	PRURL         string         `json:"pr_url,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// IntakeItem represents an external request/result submitted through the narrow submit door
// and routed internally into harness automation pipelines.
type IntakeItem struct {
	ID               string       `json:"id"`
	SourceProject    string       `json:"source_project"`
	Kind             string       `json:"kind"`            // task | result | remediation | report
	RoutedPipeline   string       `json:"routed_pipeline"` // e.g. orchestrator-queue | check-result-log | stage-4-remediation | feedback-inbox
	Title            string       `json:"title"`
	Body             string       `json:"body"`
	PayloadJSON      string       `json:"payload_json,omitempty"`
	Caller           string       `json:"caller"`
	Status           IntakeStatus `json:"status"`
	DispatchedTaskID string       `json:"dispatched_task_id,omitempty"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}

func (s *Store) migrateCapabilities() error {
	schema := `
CREATE TABLE IF NOT EXISTS delivery_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	bundle_id TEXT NOT NULL,
	domain TEXT NOT NULL,
	channel TEXT NOT NULL,
	project TEXT NOT NULL DEFAULT '',
	stacks_json TEXT NOT NULL DEFAULT '[]',
	skills_json TEXT NOT NULL DEFAULT '[]',
	caller TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_delivery_logs_project_created ON delivery_logs(project, id DESC);
CREATE INDEX IF NOT EXISTS idx_delivery_logs_bundle ON delivery_logs(bundle_id);

CREATE TABLE IF NOT EXISTS feedback_reports (
	id TEXT PRIMARY KEY,
	fingerprint TEXT NOT NULL,
	source_project TEXT NOT NULL,
	bundle_id TEXT NOT NULL DEFAULT '',
	target TEXT NOT NULL DEFAULT 'skill',
	command_or_tool TEXT NOT NULL DEFAULT '',
	severity TEXT NOT NULL DEFAULT 'medium',
	domain TEXT NOT NULL,
	category TEXT NOT NULL,
	symptom TEXT NOT NULL,
	evidence TEXT NOT NULL DEFAULT '',
	proposal TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	triage_note TEXT NOT NULL DEFAULT '',
	issue_url TEXT NOT NULL DEFAULT '',
	pr_url TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_feedback_reports_status_created ON feedback_reports(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_feedback_reports_fingerprint ON feedback_reports(fingerprint);

CREATE TABLE IF NOT EXISTS intake_items (
	id TEXT PRIMARY KEY,
	source_project TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL,
	routed_pipeline TEXT NOT NULL,
	title TEXT NOT NULL,
	body TEXT NOT NULL DEFAULT '',
	payload_json TEXT NOT NULL DEFAULT '{}',
	caller TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	dispatched_task_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_intake_items_project_created ON intake_items(source_project, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_intake_items_status_created ON intake_items(status, created_at DESC);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate capability tables: %w", err)
	}

	// Additive column upgrades for existing SQLite databases created before narrow-door report fields.
	upgrades := []struct {
		col string
		ddl string
	}{
		{"target", "ALTER TABLE feedback_reports ADD COLUMN target TEXT NOT NULL DEFAULT 'skill'"},
		{"command_or_tool", "ALTER TABLE feedback_reports ADD COLUMN command_or_tool TEXT NOT NULL DEFAULT ''"},
		{"severity", "ALTER TABLE feedback_reports ADD COLUMN severity TEXT NOT NULL DEFAULT 'medium'"},
		{"triage_note", "ALTER TABLE feedback_reports ADD COLUMN triage_note TEXT NOT NULL DEFAULT ''"},
	}
	for _, u := range upgrades {
		has, err := s.tableHasColumn("feedback_reports", u.col)
		if err != nil {
			return fmt.Errorf("check column feedback_reports.%s: %w", u.col, err)
		}
		if !has {
			if _, err := s.db.Exec(u.ddl); err != nil {
				return fmt.Errorf("add column feedback_reports.%s: %w", u.col, err)
			}
		}
	}
	return nil
}

func (s *Store) tableHasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// RecordDeliveryLog appends a skill bundle delivery provenance record.
func (s *Store) RecordDeliveryLog(ctx context.Context, entry DeliveryLog) error {
	stacksJSON, err := json.Marshal(entry.Stacks)
	if err != nil {
		return fmt.Errorf("marshal delivery stacks: %w", err)
	}
	skillsJSON, err := json.Marshal(entry.Skills)
	if err != nil {
		return fmt.Errorf("marshal delivery skills: %w", err)
	}
	created := nowStr()
	if !entry.CreatedAt.IsZero() {
		created = entry.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO delivery_logs(bundle_id, domain, channel, project, stacks_json, skills_json, caller, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, entry.BundleID, entry.Domain, entry.Channel, entry.Project, string(stacksJSON), string(skillsJSON), entry.Caller, created)
	if err != nil {
		return fmt.Errorf("insert delivery log: %w", err)
	}
	return nil
}

// ListDeliveryLogs returns the most recent delivery provenance records.
func (s *Store) ListDeliveryLogs(ctx context.Context, project string, limit int) ([]DeliveryLog, error) {
	if limit <= 0 {
		limit = 20
	}
	var (
		rows *sql.Rows
		err  error
	)
	if strings.TrimSpace(project) != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, bundle_id, domain, channel, project, stacks_json, skills_json, caller, created_at
			FROM delivery_logs
			WHERE project = ?
			ORDER BY id DESC
			LIMIT ?
		`, strings.TrimSpace(project), limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, bundle_id, domain, channel, project, stacks_json, skills_json, caller, created_at
			FROM delivery_logs
			ORDER BY id DESC
			LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DeliveryLog
	for rows.Next() {
		var d DeliveryLog
		var stacksRaw, skillsRaw, created string
		if err := rows.Scan(&d.ID, &d.BundleID, &d.Domain, &d.Channel, &d.Project, &stacksRaw, &skillsRaw, &d.Caller, &created); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(stacksRaw), &d.Stacks)
		_ = json.Unmarshal([]byte(skillsRaw), &d.Skills)
		d.CreatedAt = parseTime(created)
		out = append(out, d)
	}
	return out, rows.Err()
}

// CreateFeedbackReport inserts a new external report or returns an existing open duplicate with created=false.
func (s *Store) CreateFeedbackReport(ctx context.Context, rep FeedbackReport) (*FeedbackReport, bool, error) {
	if strings.TrimSpace(rep.Fingerprint) != "" {
		existing, err := s.findOpenFeedbackByFingerprint(ctx, rep.Fingerprint)
		if err == nil && existing != nil {
			return existing, false, nil
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, false, err
		}
	}

	now := nowStr()
	if rep.Status == "" {
		rep.Status = FeedbackReceived
	}
	if rep.Target == "" {
		rep.Target = "skill"
	}
	if rep.Severity == "" {
		rep.Severity = "medium"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO feedback_reports(
			id, fingerprint, source_project, bundle_id, target, command_or_tool, severity,
			domain, category, symptom, evidence, proposal, status, triage_note, issue_url, pr_url, created_at, updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rep.ID, rep.Fingerprint, rep.SourceProject, rep.BundleID, rep.Target, rep.CommandOrTool, rep.Severity,
		rep.Domain, rep.Category, rep.Symptom, rep.Evidence, rep.Proposal, string(rep.Status), rep.TriageNote, rep.IssueURL, rep.PRURL, now, now)
	if err != nil {
		return nil, false, fmt.Errorf("insert feedback report: %w", err)
	}
	created, err := s.GetFeedbackReport(ctx, rep.ID)
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

func (s *Store) findOpenFeedbackByFingerprint(ctx context.Context, fp string) (*FeedbackReport, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, fingerprint, source_project, bundle_id, target, command_or_tool, severity,
		       domain, category, symptom, evidence, proposal, status, triage_note, issue_url, pr_url, created_at, updated_at
		FROM feedback_reports
		WHERE fingerprint = ? AND status IN (?, ?, ?)
		ORDER BY created_at DESC
		LIMIT 1
	`, fp, string(FeedbackReceived), string(FeedbackTriaging), string(FeedbackAccepted))
	return scanFeedbackReport(row)
}

// GetFeedbackReport retrieves a single feedback report by ID.
func (s *Store) GetFeedbackReport(ctx context.Context, id string) (*FeedbackReport, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, fingerprint, source_project, bundle_id, target, command_or_tool, severity,
		       domain, category, symptom, evidence, proposal, status, triage_note, issue_url, pr_url, created_at, updated_at
		FROM feedback_reports
		WHERE id = ?
	`, id)
	return scanFeedbackReport(row)
}

// ListFeedbackReports lists feedback reports optionally filtered by status and target.
func (s *Store) ListFeedbackReports(ctx context.Context, status string, limit int) ([]FeedbackReport, error) {
	return s.ListFeedbackReportsFiltered(ctx, status, "", limit)
}

// ListFeedbackReportsFiltered lists feedback reports optionally filtered by status and target (cli|mcp|skill|harness).
func (s *Store) ListFeedbackReportsFiltered(ctx context.Context, status, target string, limit int) ([]FeedbackReport, error) {
	if limit <= 0 {
		limit = 30
	}
	normStatus := strings.ToUpper(strings.TrimSpace(status))
	if normStatus == "ALL" {
		normStatus = ""
	}
	normTarget := strings.ToLower(strings.TrimSpace(target))
	if normTarget == "all" {
		normTarget = ""
	}

	var (
		rows *sql.Rows
		err  error
	)
	if normStatus == "OPEN" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, fingerprint, source_project, bundle_id, target, command_or_tool, severity,
			       domain, category, symptom, evidence, proposal, status, triage_note, issue_url, pr_url, created_at, updated_at
			FROM feedback_reports
			WHERE status IN (?, ?, ?)
			  AND (? = '' OR target = ?)
			ORDER BY created_at DESC
			LIMIT ?
		`, string(FeedbackReceived), string(FeedbackTriaging), string(FeedbackAccepted), normTarget, normTarget, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, fingerprint, source_project, bundle_id, target, command_or_tool, severity,
			       domain, category, symptom, evidence, proposal, status, triage_note, issue_url, pr_url, created_at, updated_at
			FROM feedback_reports
			WHERE (? = '' OR status = ?)
			  AND (? = '' OR target = ?)
			ORDER BY created_at DESC
			LIMIT ?
		`, normStatus, normStatus, normTarget, normTarget, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FeedbackReport
	for rows.Next() {
		rep, err := scanFeedbackReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rep)
	}
	return out, rows.Err()
}

// UpdateFeedbackReportTriage updates lifecycle status, triage note, and optional issue/PR URLs.
func (s *Store) UpdateFeedbackReportTriage(ctx context.Context, id string, status FeedbackStatus, note, issueURL, prURL string) (*FeedbackReport, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE feedback_reports
		SET status = ?,
		    triage_note = COALESCE(NULLIF(?, ''), triage_note),
		    issue_url = COALESCE(NULLIF(?, ''), issue_url),
		    pr_url = COALESCE(NULLIF(?, ''), pr_url),
		    updated_at = ?
		WHERE id = ?
	`, string(status), strings.TrimSpace(note), strings.TrimSpace(issueURL), strings.TrimSpace(prURL), nowStr(), id)
	if err != nil {
		return nil, fmt.Errorf("update feedback report %s: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	return s.GetFeedbackReport(ctx, id)
}

// UpdateFeedbackReportStatus updates lifecycle status and optional GitHub issue/PR URLs.
func (s *Store) UpdateFeedbackReportStatus(ctx context.Context, id string, status FeedbackStatus, issueURL, prURL string) error {
	_, err := s.UpdateFeedbackReportTriage(ctx, id, status, "", issueURL, prURL)
	return err
}

// CreateIntakeItem persists an external submission routed through the narrow submit door.
func (s *Store) CreateIntakeItem(ctx context.Context, item IntakeItem) (*IntakeItem, error) {
	now := nowStr()
	if item.Status == "" {
		item.Status = IntakeQueued
	}
	if strings.TrimSpace(item.PayloadJSON) == "" {
		item.PayloadJSON = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO intake_items(
			id, source_project, kind, routed_pipeline, title, body, payload_json, caller, status, dispatched_task_id, created_at, updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, item.ID, item.SourceProject, item.Kind, item.RoutedPipeline, item.Title, item.Body, item.PayloadJSON, item.Caller, string(item.Status), item.DispatchedTaskID, now, now)
	if err != nil {
		return nil, fmt.Errorf("insert intake item: %w", err)
	}
	return s.GetIntakeItem(ctx, item.ID)
}

// GetIntakeItem fetches one intake item by ID.
func (s *Store) GetIntakeItem(ctx context.Context, id string) (*IntakeItem, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, source_project, kind, routed_pipeline, title, body, payload_json, caller, status, dispatched_task_id, created_at, updated_at
		FROM intake_items
		WHERE id = ?
	`, id)
	return scanIntakeItem(row)
}

// ListIntakeItems lists recent external intake items with optional project/status filters.
func (s *Store) ListIntakeItems(ctx context.Context, project, status string, limit int) ([]IntakeItem, error) {
	if limit <= 0 {
		limit = 30
	}
	normProj := strings.TrimSpace(project)
	normStatus := strings.ToUpper(strings.TrimSpace(status))
	if normStatus == "ALL" {
		normStatus = ""
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source_project, kind, routed_pipeline, title, body, payload_json, caller, status, dispatched_task_id, created_at, updated_at
		FROM intake_items
		WHERE (? = '' OR source_project = ?)
		  AND (? = '' OR status = ?)
		ORDER BY created_at DESC
		LIMIT ?
	`, normProj, normProj, normStatus, normStatus, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []IntakeItem
	for rows.Next() {
		item, err := scanIntakeItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

// UpdateIntakeDispatch records that an intake item was dispatched to an internal orchestrator task.
func (s *Store) UpdateIntakeDispatch(ctx context.Context, id string, status IntakeStatus, dispatchedTaskID string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE intake_items
		SET status = ?, dispatched_task_id = COALESCE(NULLIF(?, ''), dispatched_task_id), updated_at = ?
		WHERE id = ?
	`, string(status), strings.TrimSpace(dispatchedTaskID), nowStr(), id)
	if err != nil {
		return fmt.Errorf("update intake %s: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanFeedbackReport(sc rowScanner) (*FeedbackReport, error) {
	var r FeedbackReport
	var status, created, updated string
	err := sc.Scan(
		&r.ID, &r.Fingerprint, &r.SourceProject, &r.BundleID, &r.Target, &r.CommandOrTool, &r.Severity,
		&r.Domain, &r.Category, &r.Symptom, &r.Evidence, &r.Proposal, &status, &r.TriageNote, &r.IssueURL, &r.PRURL, &created, &updated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Status = FeedbackStatus(status)
	r.CreatedAt = parseTime(created)
	r.UpdatedAt = parseTime(updated)
	return &r, nil
}

func scanIntakeItem(sc rowScanner) (*IntakeItem, error) {
	var item IntakeItem
	var status, created, updated string
	err := sc.Scan(
		&item.ID, &item.SourceProject, &item.Kind, &item.RoutedPipeline,
		&item.Title, &item.Body, &item.PayloadJSON, &item.Caller,
		&status, &item.DispatchedTaskID, &created, &updated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	item.Status = IntakeStatus(status)
	item.CreatedAt = parseTime(created)
	item.UpdatedAt = parseTime(updated)
	return &item, nil
}
