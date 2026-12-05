package core

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

const intakeBacklogScopeKey = "intake:global"

// IntakeDispatcher bridges black-box external submissions and accepted bug reports
// directly into the central SQLite orchestrator_tasks queue.
type IntakeDispatcher struct {
	store *store.Store
}

// NewIntakeDispatcher creates an AutomationDispatcher backed by SQLite orchestrator_tasks.
func NewIntakeDispatcher(st *store.Store) *IntakeDispatcher {
	if st == nil {
		return nil
	}
	return &IntakeDispatcher{store: st}
}

func (d *IntakeDispatcher) DispatchIntake(ctx context.Context, item capability.IntakeItem) (string, error) {
	if d == nil || d.store == nil {
		return "", nil
	}
	existing, err := d.store.ListOrchestratorTasks(ctx, intakeBacklogScopeKey)
	if err != nil {
		return "", err
	}

	taskID := "EXT-" + strings.TrimPrefix(item.ID, "in_")
	taskID = strings.TrimPrefix(taskID, "fb_")
	if len(taskID) > 20 {
		taskID = taskID[:20]
	}

	priority := 2
	if item.Kind == "remediation" || item.RoutedPipeline == "report-accepted-improvement" {
		priority = 1
	}

	targetNode := strings.TrimSpace(item.SourceProject)
	if targetNode == "" || targetNode == "external" {
		targetNode = "dev-automation"
	}

	nextOrder := len(existing) + 1
	existing = append(existing, store.OrchestratorTask{
		ScopeKey:   intakeBacklogScopeKey,
		TaskID:     taskID,
		Title:      item.Title,
		Priority:   priority,
		Order:      nextOrder,
		Status:     "PENDING",
		TargetNode: targetNode,
	})
	if err := d.store.UpsertOrchestratorTasks(ctx, intakeBacklogScopeKey, existing); err != nil {
		return "", err
	}
	return taskID, nil
}

// handleReports lets the central chat/orchestrator module periodically review accumulated
// external CLI/MCP/skill bug & improvement reports, accept them into the improvement backlog, or drop them.
func (e *Engine) handleReports(ctx context.Context, msg IncomingMessage, arg string) (OutgoingMessage, error) {
	fields := strings.Fields(strings.TrimSpace(arg))
	if len(fields) == 0 || strings.EqualFold(fields[0], "list") {
		status := "OPEN"
		target := ""
		for _, tok := range fields {
			l := strings.ToLower(tok)
			switch l {
			case "list":
			case "all", "open", "received", "accepted", "dropped":
				status = strings.ToUpper(l)
			case "cli", "mcp", "skill", "harness":
				target = l
			}
		}
		items, err := e.store.ListFeedbackReportsFiltered(ctx, status, target, 20)
		if err != nil {
			return OutgoingMessage{}, err
		}
		if len(items) == 0 {
			return OutgoingMessage{
				Channel: msg.Channel,
				ChatID:  msg.ChatID,
				Text:    fmt.Sprintf("No external reports (status=%s, target=%s). Use `rd-harness report \"<msg>\"` or MCP `rd_report` to file one.", status, nonEmptyOr(target, "all")),
			}, nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "External Reports (status=%s, target=%s, count=%d):\n", status, nonEmptyOr(target, "all"), len(items))
		for _, r := range items {
			cmdPart := ""
			if r.CommandOrTool != "" {
				cmdPart = fmt.Sprintf(" cmd=%s", r.CommandOrTool)
			}
			fmt.Fprintf(&b, "- `%s` [%s | %s/%s | sev=%s%s] (%s): %s\n",
				r.ID, r.Status, r.Target, r.Category, r.Severity, cmdPart, r.SourceProject, r.Symptom)
		}
		b.WriteString("\nActions: `/reports accept <id> [note]` (queue for fix) | `/reports drop <id> [note]` (dismiss)")
		return OutgoingMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: b.String()}, nil
	}

	action := strings.ToLower(fields[0])
	if (action == "accept" || action == "drop") && len(fields) >= 2 {
		id := fields[1]
		note := ""
		if len(fields) > 2 {
			note = strings.Join(fields[2:], " ")
		}
		nextStatus := store.FeedbackAccepted
		if action == "drop" {
			nextStatus = store.FeedbackDropped
		}
		updated, err := e.store.UpdateFeedbackReportTriage(ctx, id, nextStatus, note, "", "")
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return OutgoingMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: fmt.Sprintf("Report `%s` not found.", id)}, nil
			}
			return OutgoingMessage{}, err
		}

		if action == "accept" {
			scopeKey := fmt.Sprintf("chat:%s:%s", msg.Channel, msg.ChatID)
			existing, _ := e.store.ListOrchestratorTasks(ctx, scopeKey)
			taskID := "REP-" + strings.TrimPrefix(updated.ID, "fb_")
			if len(taskID) > 20 {
				taskID = taskID[:20]
			}
			title := fmt.Sprintf("[%s/%s] %s", updated.Target, updated.Category, updated.Symptom)
			if len([]rune(title)) > 90 {
				title = string([]rune(title)[:90]) + "..."
			}
			existing = append(existing, store.OrchestratorTask{
				ScopeKey:   scopeKey,
				TaskID:     taskID,
				Title:      title,
				Priority:   1,
				Order:      len(existing) + 1,
				Status:     "PENDING",
				TargetNode: "dev-automation",
			})
			_ = e.store.UpsertOrchestratorTasks(ctx, scopeKey, existing)
			return OutgoingMessage{
				Channel: msg.Channel,
				ChatID:  msg.ChatID,
				Text:    fmt.Sprintf("Accepted report `%s` -> queued improvement task `%s` in `/tasks` (target=dev-automation).", updated.ID, taskID),
			}, nil
		}

		return OutgoingMessage{
			Channel: msg.Channel,
			ChatID:  msg.ChatID,
			Text:    fmt.Sprintf("Dropped report `%s` (note: %s).", updated.ID, nonEmptyOr(note, "none")),
		}, nil
	}

	return OutgoingMessage{
		Channel: msg.Channel,
		ChatID:  msg.ChatID,
		Text:    "Usage: /reports [list [open|all|cli|mcp|skill]] | /reports accept <id> [note] | /reports drop <id> [note]",
	}, nil
}

func nonEmptyOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
