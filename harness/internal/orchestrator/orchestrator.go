package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
)

const maxNormalizedTaskIDBytes = 32

// TaskDispatcher bridges Orchestrator task decisions to internal execution subsystems
// (e.g. Stage 1-4 Engine, No-AI Runner, or specialized sub-agents).
type TaskDispatcher interface {
	Dispatch(ctx context.Context, req HandoffRequest, node *NodeInfo, task TaskItem) (DispatchOutcome, error)
}

// PlanOnlyDispatcher is the default lightweight dispatcher that queues prioritized tasks
// without executing mutations until worker execution hooks are attached.
type PlanOnlyDispatcher struct{}

func (PlanOnlyDispatcher) Dispatch(_ context.Context, _ HandoffRequest, node *NodeInfo, task TaskItem) (DispatchOutcome, error) {
	target := task.TargetNode
	if target == "" && node != nil {
		target = node.Name
	}
	if target == "" {
		target = "unassigned"
	}
	return DispatchOutcome{
		TaskID:  task.ID,
		Status:  "QUEUED",
		Summary: fmt.Sprintf("Queued task %q (order=%d, priority=P%d, node=%s)", task.Title, task.Order, task.Priority, target),
	}, nil
}

// Service is the central orchestration brain (default model: claude-haiku-5-5).
// It is decoupled from user-facing chat formatting and owns context/node/skill discovery,
// persistent SQLite task queueing, dependency-aware ordering, remaining-work calculation, and internal dispatching.
type Service struct {
	cfg          *config.HarnessConfig
	execReg      *executor.Registry
	ctxReg       ContextRegistry
	backlogStore BacklogStore
	dispatcher   TaskDispatcher

	mu       sync.RWMutex
	backlogs map[string]BacklogSnapshot
}

func NewService(cfg *config.HarnessConfig, execReg *executor.Registry, ctxReg ContextRegistry, dispatcher TaskDispatcher) *Service {
	if dispatcher == nil {
		dispatcher = PlanOnlyDispatcher{}
	}
	var bs BacklogStore
	if candidate, ok := ctxReg.(BacklogStore); ok {
		bs = candidate
	}
	return &Service{
		cfg:          cfg,
		execReg:      execReg,
		ctxReg:       ctxReg,
		backlogStore: bs,
		dispatcher:   dispatcher,
		backlogs:     make(map[string]BacklogSnapshot),
	}
}

// ModelBinding returns the configured (adapter, model) pair for central orchestration.
func (s *Service) ModelBinding() config.RoleModel {
	return s.cfg.Conversation.Orchestrator
}

// SnapshotContext gathers discoverable nodes, active project threads, skills, and persisted task backlog for a chat scope.
func (s *Service) SnapshotContext(ctx context.Context, channel, chatID string) (ContextSnapshot, error) {
	var bound *NodeInfo
	var nodes []NodeInfo
	var threads []ActiveThreadSummary
	var skills []SkillSummary

	if s.ctxReg != nil {
		bound, _ = s.ctxReg.ResolveBoundNode(ctx, channel, chatID)
		if n, err := s.ctxReg.ListNodes(ctx); err == nil {
			nodes = n
		}
		if th, err := s.ctxReg.ListActiveThreads(ctx); err == nil {
			threads = th
		}
		if sk, err := s.ctxReg.ListSkills(ctx); err == nil {
			skills = sk
		}
	}

	scopeKey := scopeKeyFor(channel, chatID, bound)
	backlog := s.GetBacklogContext(ctx, scopeKey)
	return ContextSnapshot{
		BoundNode:     bound,
		Nodes:         nodes,
		ActiveThreads: threads,
		Skills:        skills,
		Backlog:       backlog,
	}, nil
}

// GetBacklogContext loads the prioritized task backlog from SQLite (if attached) or in-memory cache.
func (s *Service) GetBacklogContext(ctx context.Context, scopeKey string) BacklogSnapshot {
	if s.backlogStore != nil {
		if persisted, err := s.backlogStore.ListTasks(ctx, scopeKey); err == nil && len(persisted) > 0 {
			snap := computeBacklog(scopeKey, nil, persisted)
			s.mu.Lock()
			s.backlogs[scopeKey] = snap
			s.mu.Unlock()
			return snap
		}
	}
	return s.GetBacklog(scopeKey)
}

// GetBacklog returns the latest prioritized task backlog and remaining count for scopeKey.
func (s *Service) GetBacklog(scopeKey string) BacklogSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if snap, ok := s.backlogs[scopeKey]; ok {
		return snap
	}
	return BacklogSnapshot{ScopeKey: scopeKey}
}

// HandleHandoff receives a normalized requirement from ChatResponder, consults the Orchestrator AI
// (default: claude-haiku), updates prioritized/ordered backlog + remaining work, and dispatches next work.
func (s *Service) HandleHandoff(ctx context.Context, req HandoffRequest) (OrchestrationResult, error) {
	binding := s.ModelBinding()
	execAdapter, err := s.execReg.Get(binding.Adapter)
	if err != nil {
		return OrchestrationResult{}, fmt.Errorf("orchestrator adapter %q unavailable: %w", binding.Adapter, err)
	}

	snap, err := s.SnapshotContext(ctx, req.Channel, req.ChatID)
	if err != nil {
		return OrchestrationResult{}, err
	}

	workDir := s.cfg.CentralRepoDir
	if snap.BoundNode != nil && snap.BoundNode.RootPath != "" {
		workDir = snap.BoundNode.RootPath
	}
	if workDir == "" {
		workDir = s.cfg.RuntimeDir
	}

	staticCatalogPayload, _ := json.MarshalIndent(struct {
		BoundNode *NodeInfo      `json:"bound_node,omitempty"`
		Nodes     []NodeInfo     `json:"nodes"`
		Skills    []SkillSummary `json:"skills"`
	}{
		BoundNode: snap.BoundNode,
		Nodes:     snap.Nodes,
		Skills:    snap.Skills,
	}, "", "  ")

	dynamicStatePayload, _ := json.MarshalIndent(struct {
		ActiveThreads []ActiveThreadSummary `json:"active_threads,omitempty"`
		Backlog       BacklogSnapshot       `json:"backlog"`
	}{
		ActiveThreads: snap.ActiveThreads,
		Backlog:       snap.Backlog,
	}, "", "  ")

	handoffPayload, _ := json.MarshalIndent(req, "", "  ")

	// Place semi-static rules + project nodes + skill catalog in SystemPrompt so Anthropic Prompt Caching
	// (cache_control: ephemeral) caches them across turns while keeping volatile handoff/backlog in Prompt (VR-8).
	execReq := executor.Request{
		WorkDir: workDir,
		SystemPrompt: strings.Join([]string{
			"You are the Central Orchestrator inside rd-harness.",
			"You do NOT talk directly to the end user; a separate ChatResponder translates your structured result into chat.",
			"Your responsibilities:",
			"1. Inspect the registered project/context nodes, active project threads, and central skill catalog.",
			"2. Decompose or update the persisted task queue with clear execution order (order=1..N), priority (priority=1 highest .. 5 lowest), short ASCII task IDs (<=32 chars), and depends_on IDs when tasks must wait.",
			"3. Calculate remaining_count accurately (count of tasks whose status is neither DONE nor CANCELLED) and select next_task_id from runnable tasks.",
			"4. Choose action=DISPATCH_TASKS to register/plan/reorder tasks in the queue without running a worker yet, EXECUTE_TASK when the user explicitly asks to execute/run/implement/fix a task now, ASK_USER when critical input is missing, or REPORT_STATUS for status queries.",
			"Do NOT modify files.",
			"",
			"=== Registered Nodes & Skill Catalog (Cacheable Context) ===",
			string(staticCatalogPayload),
		}, "\n"),
		History:    req.History,
		Prompt:     fmt.Sprintf("=== Handoff From ChatResponder ===\n%s\n\n=== Active Threads & Current Backlog ===\n%s", string(handoffPayload), string(dynamicStatePayload)),
		Mode:       executor.ModeReadOnly,
		JSONSchema: OrchestratorDecisionSchema,
		Timeout:    s.cfg.StepTimeout(),
		Model:      binding.Model,
	}

	resp, err := execAdapter.Run(ctx, execReq)
	if err != nil {
		return OrchestrationResult{}, fmt.Errorf("orchestrator (%s/%s) failed: %w", binding.Adapter, binding.Model, err)
	}

	rawJSON := resp.Structured
	if rawJSON == "" {
		rawJSON, err = executor.ExtractJSONObject(resp.TextOutput)
		if err != nil {
			return OrchestrationResult{}, fmt.Errorf("orchestrator returned invalid structured decision: %w", err)
		}
	}

	var decision OrchestrationDecision
	if err := json.Unmarshal([]byte(rawJSON), &decision); err != nil {
		return OrchestrationResult{}, fmt.Errorf("unmarshal orchestrator decision: %w", err)
	}

	// Deterministic normalization: re-read latest persisted tasks AFTER the LLM call so concurrent worker
	// completions (DONE/BLOCKED/IN_PROGRESS) or fast-track /cancel (CANCELLED) are never clobbered (Golden Set B #2).
	scopeKey := scopeKeyFor(req.Channel, req.ChatID, snap.BoundNode)
	latestPrevious := snap.Backlog.Tasks
	if s.backlogStore != nil {
		if fresh, lErr := s.backlogStore.ListTasks(ctx, scopeKey); lErr == nil {
			latestPrevious = fresh
		}
	}
	updatedBacklog := computeBacklog(scopeKey, decision.Tasks, latestPrevious)
	if s.backlogStore != nil {
		if err := s.backlogStore.SaveTasks(ctx, scopeKey, updatedBacklog.Tasks); err != nil {
			return OrchestrationResult{}, fmt.Errorf("persist orchestrator backlog: %w", err)
		}
		// Re-read authoritative persisted state after protected ON CONFLICT upsert.
		if authoritative, lErr := s.backlogStore.ListTasks(ctx, scopeKey); lErr == nil && len(authoritative) > 0 {
			updatedBacklog = computeBacklog(scopeKey, nil, authoritative)
		}
	}
	decision.Tasks = updatedBacklog.Tasks
	decision.RemainingCount = updatedBacklog.RemainingCount
	if updatedBacklog.NextTask != nil {
		decision.NextTaskID = updatedBacklog.NextTask.ID
	} else {
		decision.NextTaskID = ""
	}

	s.mu.Lock()
	s.backlogs[scopeKey] = updatedBacklog
	s.mu.Unlock()

	var dispatches []DispatchOutcome
	if (decision.Action == "DISPATCH_TASKS" || decision.Action == "EXECUTE_TASK") && updatedBacklog.NextTask != nil && s.dispatcher != nil {
		targetNode := findNode(snap.Nodes, decision.SelectedNode, snap.BoundNode)
		dispatchReq := req
		metaCopy := make(map[string]string, len(req.Metadata)+2)
		for k, v := range req.Metadata {
			metaCopy[k] = v
		}
		metaCopy["orchestrator_action"] = decision.Action
		metaCopy["scope_key"] = scopeKey
		dispatchReq.Metadata = metaCopy

		if outcome, dErr := s.dispatcher.Dispatch(ctx, dispatchReq, targetNode, *updatedBacklog.NextTask); dErr == nil {
			dispatches = append(dispatches, outcome)
		} else {
			dispatches = append(dispatches, DispatchOutcome{
				TaskID:  updatedBacklog.NextTask.ID,
				Status:  "FAILED",
				Summary: dErr.Error(),
			})
		}
	}

	return OrchestrationResult{
		Decision:        decision,
		Backlog:         updatedBacklog,
		Dispatches:      dispatches,
		ModelUsed:       fmt.Sprintf("%s/%s", binding.Adapter, binding.Model),
		AvailableNodes:  len(snap.Nodes),
		AvailableSkills: len(snap.Skills),
	}, nil
}

func scopeKeyFor(channel, chatID string, bound *NodeInfo) string {
	if bound != nil && bound.Name != "" {
		return "project:" + bound.Name
	}
	return fmt.Sprintf("chat:%s:%s", channel, chatID)
}

// computeBacklog merges incoming task updates by ID onto previous persisted tasks (never silently wiping prior work
// or downgrading active IN_PROGRESS / terminal DONE / CANCELLED statuses), sorts deterministically by (Order, Priority, ID),
// and selects the first runnable PENDING NextTask whose DependsOn are all DONE or CANCELLED (B-08, Golden Set B #2/#3).
func computeBacklog(scopeKey string, incoming, previous []TaskItem) BacklogSnapshot {
	reservedIDs, maxOrder := scanExplicitTasks(previous, incoming)
	mergedByID := make(map[string]TaskItem, len(previous)+len(incoming))
	orderKeys := make([]string, 0, len(previous)+len(incoming))

	applyTask := func(raw TaskItem, fromIncoming bool) {
		t := normalizeTaskFields(raw, reservedIDs, &maxOrder)
		if existing, ok := mergedByID[t.ID]; ok {
			mergedByID[t.ID] = mergeTaskItem(existing, t, fromIncoming)
			return
		}
		mergedByID[t.ID] = t
		orderKeys = append(orderKeys, t.ID)
	}

	for _, t := range previous {
		applyTask(t, false)
	}
	for _, t := range incoming {
		applyTask(t, true)
	}

	normalized := make([]TaskItem, 0, len(orderKeys))
	for _, id := range orderKeys {
		normalized = append(normalized, mergedByID[id])
	}

	sort.SliceStable(normalized, func(i, j int) bool {
		if normalized[i].Order != normalized[j].Order {
			return normalized[i].Order < normalized[j].Order
		}
		if normalized[i].Priority != normalized[j].Priority {
			return normalized[i].Priority < normalized[j].Priority
		}
		return normalized[i].ID < normalized[j].ID
	})

	resolvedSet, completed, remaining := tallyBacklogStatuses(normalized)
	nextTask := selectNextPendingTask(normalized, resolvedSet)

	return BacklogSnapshot{
		ScopeKey:       scopeKey,
		Tasks:          normalized,
		TotalCount:     len(normalized),
		CompletedCount: completed,
		RemainingCount: remaining,
		NextTask:       nextTask,
		UpdatedAt:      time.Now().UTC(),
	}
}

func scanExplicitTasks(groups ...[]TaskItem) (map[string]struct{}, int) {
	reserved := make(map[string]struct{})
	maxOrder := 0
	for _, group := range groups {
		for _, t := range group {
			if id := NormalizeTaskID(t.ID); id != "" {
				reserved[id] = struct{}{}
			}
			if t.Order > maxOrder {
				maxOrder = t.Order
			}
		}
	}
	return reserved, maxOrder
}

func normalizeTaskFields(t TaskItem, reserved map[string]struct{}, maxOrder *int) TaskItem {
	id := NormalizeTaskID(t.ID)
	if id == "" {
		for seq := 1; ; seq++ {
			cand := fmt.Sprintf("T-%d", seq)
			if _, exists := reserved[cand]; !exists {
				id = cand
				reserved[id] = struct{}{}
				break
			}
		}
	}
	t.ID = id
	if len(t.DependsOn) > 0 {
		normDeps := make([]string, 0, len(t.DependsOn))
		for _, dep := range t.DependsOn {
			if nd := NormalizeTaskID(dep); nd != "" {
				normDeps = append(normDeps, nd)
			}
		}
		t.DependsOn = normDeps
	}
	if t.Status == "" {
		t.Status = "PENDING"
	}
	if t.Priority <= 0 {
		t.Priority = 3
	}
	if t.Order <= 0 {
		*maxOrder++
		t.Order = *maxOrder
	}
	return t
}

func mergeTaskItem(existing, incoming TaskItem, fromIncoming bool) TaskItem {
	if strings.TrimSpace(incoming.Title) == "" {
		incoming.Title = existing.Title
	}
	if incoming.TargetNode == "" {
		incoming.TargetNode = existing.TargetNode
	}
	if len(incoming.Skills) == 0 {
		incoming.Skills = existing.Skills
	}
	if len(incoming.DependsOn) == 0 {
		incoming.DependsOn = existing.DependsOn
	}
	// Never allow a stale LLM snapshot to overwrite an active worker (IN_PROGRESS) or terminal (DONE/CANCELLED) state.
	if fromIncoming && isProtectedTaskStatus(existing.Status) {
		incoming.Status = existing.Status
	}
	return incoming
}

func tallyBacklogStatuses(tasks []TaskItem) (map[string]struct{}, int, int) {
	resolvedSet := make(map[string]struct{}, len(tasks))
	completed := 0
	remaining := 0
	for _, t := range tasks {
		switch t.Status {
		case "DONE":
			completed++
			resolvedSet[t.ID] = struct{}{}
		case "CANCELLED":
			resolvedSet[t.ID] = struct{}{}
		default:
			remaining++
		}
	}
	return resolvedSet, completed, remaining
}

func selectNextPendingTask(tasks []TaskItem, resolvedSet map[string]struct{}) *TaskItem {
	for i := range tasks {
		t := tasks[i]
		if t.Status != "PENDING" {
			continue
		}
		if !allDependenciesDone(t.DependsOn, resolvedSet) {
			continue
		}
		tCopy := t
		return &tCopy
	}
	return nil
}

func isProtectedTaskStatus(status string) bool {
	return status == "IN_PROGRESS" || status == "DONE" || status == "CANCELLED"
}

func allDependenciesDone(deps []string, doneSet map[string]struct{}) bool {
	for _, dep := range deps {
		dep = strings.TrimSpace(dep)
		if dep == "" {
			continue
		}
		if _, ok := doneSet[dep]; !ok {
			return false
		}
	}
	return true
}

func findNode(nodes []NodeInfo, selectedName string, bound *NodeInfo) *NodeInfo {
	if selectedName != "" {
		for i := range nodes {
			if nodes[i].Name == selectedName || nodes[i].ID == selectedName {
				return &nodes[i]
			}
		}
	}
	return bound
}

// NormalizeTaskID enforces deterministic compact ASCII task IDs (<=32 bytes) so Telegram
// callback_data ("/run " + id) never hits Telegram's hard 64-byte UTF-8 limit (VR-1).
func NormalizeTaskID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var slug strings.Builder
	prevDash := false
	isPureCleanASCII := true
	for _, r := range trimmed {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			slug.WriteRune(r)
			prevDash = (r == '-')
		} else {
			isPureCleanASCII = false
			if !prevDash && slug.Len() > 0 {
				slug.WriteByte('-')
				prevDash = true
			}
		}
	}
	clean := strings.Trim(slug.String(), "-_")
	if isPureCleanASCII && len(trimmed) <= maxNormalizedTaskIDBytes {
		return trimmed
	}
	sum := sha256.Sum256([]byte(trimmed))
	hashSuffix := hex.EncodeToString(sum[:4]) // 8 hex chars
	if clean == "" {
		return "t-" + hashSuffix
	}
	maxPrefix := maxNormalizedTaskIDBytes - 1 - len(hashSuffix) // 23 bytes
	if len(clean) > maxPrefix {
		clean = strings.TrimRight(clean[:maxPrefix], "-_")
	}
	if clean == "" {
		return "t-" + hashSuffix
	}
	return clean + "-" + hashSuffix
}
