package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ChatMessage is a single persisted conversational turn stored in SQLite (SSoT for sliding context).
type ChatMessage struct {
	ID           int64
	Channel      string
	ChatID       string
	UserID       string
	Role         string // "user" | "assistant" | "system"
	Content      string
	MetadataJSON string
	CreatedAt    time.Time
}

// OrchestratorTask is a persisted queue item managed by the central Orchestrator.
type OrchestratorTask struct {
	ScopeKey   string
	TaskID     string
	Title      string
	Priority   int
	Order      int
	Status     string // PENDING | IN_PROGRESS | BLOCKED | DONE | CANCELLED
	TargetNode string
	Skills     []string
	DependsOn  []string
	UpdatedAt  time.Time
}

// ActiveRunSummary is a lightweight card describing an active project thread (Run) for Orchestrator context.
type ActiveRunSummary struct {
	RunID        string
	ProjectID    string
	ProjectName  string
	Title        string
	State        RunState
	RetryCount   int
	CurrentError string
	UpdatedAt    time.Time
}

func (s *Store) migrateChatAndQueue() error {
	schema := `
CREATE TABLE IF NOT EXISTS chat_messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	channel TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	user_id TEXT NOT NULL DEFAULT '',
	role TEXT NOT NULL,
	content TEXT NOT NULL,
	metadata_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_chat_messages_room ON chat_messages(channel, chat_id, id DESC);

CREATE TABLE IF NOT EXISTS orchestrator_tasks (
	scope_key TEXT NOT NULL,
	task_id TEXT NOT NULL,
	title TEXT NOT NULL,
	priority INTEGER NOT NULL DEFAULT 3,
	ord INTEGER NOT NULL DEFAULT 1,
	status TEXT NOT NULL DEFAULT 'PENDING',
	target_node TEXT NOT NULL DEFAULT '',
	skills_json TEXT NOT NULL DEFAULT '[]',
	depends_on_json TEXT NOT NULL DEFAULT '[]',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (scope_key, task_id)
);

CREATE INDEX IF NOT EXISTS idx_orchestrator_tasks_scope ON orchestrator_tasks(scope_key, ord ASC, priority ASC);

CREATE TABLE IF NOT EXISTS scoped_chat_sessions (
	channel TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	scope TEXT NOT NULL,
	adapter TEXT NOT NULL,
	session_id TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (channel, chat_id, scope)
);

CREATE TABLE IF NOT EXISTS chat_room_cursors (
	channel TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	reset_after_id INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (channel, chat_id)
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate chat/queue schema: %w", err)
	}
	return nil
}

// AppendChatMessage persists a user or assistant message in SQLite and returns its row ID.
func (s *Store) AppendChatMessage(ctx context.Context, msg ChatMessage) (int64, error) {
	meta := msg.MetadataJSON
	if meta == "" {
		meta = "{}"
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO chat_messages(channel, chat_id, user_id, role, content, metadata_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, msg.Channel, msg.ChatID, msg.UserID, msg.Role, msg.Content, meta, nowStr())
	if err != nil {
		return 0, fmt.Errorf("append chat message: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ListRecentChatMessages returns up to limit most-recent messages for (channel, chatID)
// after the room's /reset cursor (VR-9) in chronological order (oldest -> newest).
func (s *Store) ListRecentChatMessages(ctx context.Context, channel, chatID string, limit int) ([]ChatMessage, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, channel, chat_id, user_id, role, content, metadata_json, created_at
		FROM chat_messages
		WHERE channel = ? AND chat_id = ?
		  AND id > COALESCE((SELECT reset_after_id FROM chat_room_cursors WHERE channel = ? AND chat_id = ?), 0)
		ORDER BY id DESC
		LIMIT ?
	`, channel, chatID, channel, chatID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rev []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var created string
		if err := rows.Scan(&m.ID, &m.Channel, &m.ChatID, &m.UserID, &m.Role, &m.Content, &m.MetadataJSON, &created); err != nil {
			return nil, err
		}
		m.CreatedAt = parseTime(created)
		rev = append(rev, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(rev)
	return rev, nil
}

// UpsertOrchestratorTasks atomically upserts queue tasks for scopeKey inside a single SQLite transaction.
func (s *Store) UpsertOrchestratorTasks(ctx context.Context, scopeKey string, tasks []OrchestratorTask) error {
	if len(tasks) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := nowStr()
	for _, t := range tasks {
		skillsJSON := "[]"
		if len(t.Skills) > 0 {
			if b, mErr := json.Marshal(t.Skills); mErr == nil {
				skillsJSON = string(b)
			}
		}
		depsJSON := "[]"
		if len(t.DependsOn) > 0 {
			if b, mErr := json.Marshal(t.DependsOn); mErr == nil {
				depsJSON = string(b)
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO orchestrator_tasks(scope_key, task_id, title, priority, ord, status, target_node, skills_json, depends_on_json, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(scope_key, task_id) DO UPDATE SET
				title = excluded.title,
				priority = excluded.priority,
				ord = excluded.ord,
				status = CASE
					WHEN orchestrator_tasks.status IN ('IN_PROGRESS', 'DONE', 'CANCELLED') THEN orchestrator_tasks.status
					ELSE excluded.status
				END,
				target_node = excluded.target_node,
				skills_json = excluded.skills_json,
				depends_on_json = excluded.depends_on_json,
				updated_at = excluded.updated_at
		`, scopeKey, t.TaskID, t.Title, t.Priority, t.Order, t.Status, t.TargetNode, skillsJSON, depsJSON, now); err != nil {
			return fmt.Errorf("upsert orchestrator task %q: %w", t.TaskID, err)
		}
	}
	return tx.Commit()
}

// ListOrchestratorTasks returns all persisted queue tasks for scopeKey sorted deterministically by (order, priority, task_id).
func (s *Store) ListOrchestratorTasks(ctx context.Context, scopeKey string) ([]OrchestratorTask, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT scope_key, task_id, title, priority, ord, status, target_node, skills_json, depends_on_json, updated_at
		FROM orchestrator_tasks
		WHERE scope_key = ?
		ORDER BY ord ASC, priority ASC, task_id ASC
	`, scopeKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OrchestratorTask
	for rows.Next() {
		var t OrchestratorTask
		var skillsJSON, depsJSON, updated string
		if err := rows.Scan(&t.ScopeKey, &t.TaskID, &t.Title, &t.Priority, &t.Order, &t.Status, &t.TargetNode, &skillsJSON, &depsJSON, &updated); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(skillsJSON), &t.Skills)
		_ = json.Unmarshal([]byte(depsJSON), &t.DependsOn)
		t.UpdatedAt = parseTime(updated)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateOrchestratorTaskStatus updates a single task's status in the SQLite queue.
func (s *Store) UpdateOrchestratorTaskStatus(ctx context.Context, scopeKey, taskID, status string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE orchestrator_tasks SET status = ?, updated_at = ?
		WHERE scope_key = ? AND task_id = ?
	`, status, nowStr(), scopeKey, taskID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// TransitionOrchestratorTaskStatus atomically transitions a task to toStatus ONLY if its current status
// is in fromStatuses, preventing dying workers from overwriting CANCELLED back to BLOCKED (Golden Set B #1).
func (s *Store) TransitionOrchestratorTaskStatus(ctx context.Context, scopeKey, taskID string, fromStatuses []string, toStatus string) (bool, error) {
	if len(fromStatuses) == 0 {
		err := s.UpdateOrchestratorTaskStatus(ctx, scopeKey, taskID, toStatus)
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return err == nil, err
	}
	var f0, f1, f2, f3 string
	if len(fromStatuses) > 0 {
		f0 = fromStatuses[0]
	}
	if len(fromStatuses) > 1 {
		f1 = fromStatuses[1]
	}
	if len(fromStatuses) > 2 {
		f2 = fromStatuses[2]
	}
	if len(fromStatuses) > 3 {
		f3 = fromStatuses[3]
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE orchestrator_tasks
		SET status = ?, updated_at = ?
		WHERE scope_key = ? AND task_id = ? AND status IN (?, ?, ?, ?)
	`, toStatus, nowStr(), scopeKey, taskID, f0, f1, f2, f3)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// ClaimOrchestratorTask atomically transitions a task from PENDING or BLOCKED to IN_PROGRESS
// inside a single SQLite statement, preventing concurrent double execution (VR-2).
func (s *Store) ClaimOrchestratorTask(ctx context.Context, scopeKey, taskID string) (bool, error) {
	return s.TransitionOrchestratorTaskStatus(ctx, scopeKey, taskID, []string{"PENDING", "BLOCKED"}, "IN_PROGRESS")
}

// RecoverOrphanedQueueTasks resets any IN_PROGRESS queue tasks left behind by a crash/restart to BLOCKED (VR-4).
func (s *Store) RecoverOrphanedQueueTasks(ctx context.Context) ([]OrchestratorTask, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var orphaned []OrchestratorTask
	if err := func() error {
		rows, qErr := tx.QueryContext(ctx, `
			SELECT scope_key, task_id, title, priority, ord, status, target_node, skills_json, depends_on_json, updated_at
			FROM orchestrator_tasks
			WHERE status = 'IN_PROGRESS'
			ORDER BY scope_key ASC, ord ASC, task_id ASC
		`)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()

		for rows.Next() {
			var t OrchestratorTask
			var skillsJSON, depsJSON, updated string
			if scanErr := rows.Scan(&t.ScopeKey, &t.TaskID, &t.Title, &t.Priority, &t.Order, &t.Status, &t.TargetNode, &skillsJSON, &depsJSON, &updated); scanErr != nil {
				return scanErr
			}
			_ = json.Unmarshal([]byte(skillsJSON), &t.Skills)
			_ = json.Unmarshal([]byte(depsJSON), &t.DependsOn)
			t.UpdatedAt = parseTime(updated)
			t.Status = "BLOCKED"
			orphaned = append(orphaned, t)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}

	if len(orphaned) > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orchestrator_tasks
			SET status = 'BLOCKED', updated_at = ?
			WHERE status = 'IN_PROGRESS'
		`, nowStr()); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return orphaned, nil
}

// ListActiveRunSummaries returns compact summary cards for all non-terminal runs across projects.
func (s *Store) ListActiveRunSummaries(ctx context.Context) ([]ActiveRunSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.project_id, p.name, r.title, r.state, r.retry_count, r.current_error, r.updated_at
		FROM runs r
		JOIN projects p ON p.id = r.project_id
		WHERE r.state NOT IN (?, ?)
		ORDER BY r.updated_at DESC
	`, string(StateCompleted), string(StateCancelled))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ActiveRunSummary
	for rows.Next() {
		var a ActiveRunSummary
		var state, updated string
		if err := rows.Scan(&a.RunID, &a.ProjectID, &a.ProjectName, &a.Title, &state, &a.RetryCount, &a.CurrentError, &updated); err != nil {
			return nil, err
		}
		a.State = RunState(state)
		a.UpdatedAt = parseTime(updated)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetScopedChatSession returns the stored adapter/session_id for a specific scope (e.g. "chat" vs "ask"),
// preventing cross-command session collisions (B-08).
func (s *Store) GetScopedChatSession(ctx context.Context, channel, chatID, scope string) (adapter, sessionID string, err error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT adapter, session_id FROM scoped_chat_sessions
		WHERE channel = ? AND chat_id = ? AND scope = ?
	`, channel, chatID, scope)
	if err := row.Scan(&adapter, &sessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	return adapter, sessionID, nil
}

// UpsertScopedChatSession stores adapter/session_id scoped by (channel, chat_id, scope).
func (s *Store) UpsertScopedChatSession(ctx context.Context, channel, chatID, scope, adapter, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO scoped_chat_sessions(channel, chat_id, scope, adapter, session_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(channel, chat_id, scope) DO UPDATE SET
			adapter = excluded.adapter,
			session_id = excluded.session_id,
			updated_at = excluded.updated_at
	`, channel, chatID, scope, adapter, sessionID, nowStr())
	return err
}

// CancelRemainingOrchestratorTasks marks all PENDING or BLOCKED tasks in scopeKey as CANCELLED (VR-10).
func (s *Store) CancelRemainingOrchestratorTasks(ctx context.Context, scopeKey string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE orchestrator_tasks
		SET status = 'CANCELLED', updated_at = ?
		WHERE scope_key = ? AND status IN ('PENDING', 'BLOCKED')
	`, nowStr(), scopeKey)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CountAllChatMessages returns total append-only chat_messages rows for a room (including pre-reset audit history).
func (s *Store) CountAllChatMessages(ctx context.Context, channel, chatID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM chat_messages WHERE channel = ? AND chat_id = ?
	`, channel, chatID).Scan(&n)
	return n, err
}

// DeleteScopedChatSessions clears all scoped sessions (plus legacy chat_sessions) for a chat room on /reset,
// and advances chat_room_cursors.reset_after_id so sliding context starts clean while preserving audit logs (VR-9).
func (s *Store) DeleteScopedChatSessions(ctx context.Context, channel, chatID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM scoped_chat_sessions WHERE channel = ? AND chat_id = ?`, channel, chatID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chat_sessions WHERE channel = ? AND chat_id = ?`, channel, chatID); err != nil {
		return err
	}
	var maxID int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM chat_messages WHERE channel = ? AND chat_id = ?`, channel, chatID).Scan(&maxID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO chat_room_cursors(channel, chat_id, reset_after_id, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(channel, chat_id) DO UPDATE SET
			reset_after_id = excluded.reset_after_id,
			updated_at = excluded.updated_at
	`, channel, chatID, maxID, nowStr()); err != nil {
		return err
	}
	return tx.Commit()
}
