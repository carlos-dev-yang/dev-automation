package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/orchestrator"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/runner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

// QueueWorkerSchema enforces structured execution reports from background queue workers.
const QueueWorkerSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["status", "summary", "changed_files", "cli_commands_run", "cli_errors"],
  "properties": {
    "status": {"type": "string", "enum": ["DONE", "BLOCKED"]},
    "summary": {"type": "string"},
    "changed_files": {"type": "array", "items": {"type": "string"}},
    "cli_commands_run": {"type": "array", "items": {"type": "string"}},
    "cli_errors": {"type": "array", "items": {"type": "string"}}
  }
}`

// QueueWorkerVerdict is the structured outcome emitted by the queue worker AI.
type QueueWorkerVerdict struct {
	Status         string   `json:"status"` // DONE | BLOCKED
	Summary        string   `json:"summary"`
	ChangedFiles   []string `json:"changed_files"`
	CLICommandsRun []string `json:"cli_commands_run"`
	CLIErrors      []string `json:"cli_errors"`
}

// CLIErrorRecord captures any rd-harness CLI invocation failure into ~/.dev-automation/cli-errors.jsonl
// so the CLI/MCP track can inspect and fix issues without polluting the git workspace.
type CLIErrorRecord struct {
	Timestamp string   `json:"timestamp"`
	TaskID    string   `json:"task_id,omitempty"`
	Project   string   `json:"project,omitempty"`
	Subcmd    string   `json:"subcmd"`
	Args      []string `json:"args"`
	Error     string   `json:"error"`
	Output    string   `json:"output,omitempty"`
}

// QueueTaskOutcome captures the full execution record of a dispatched SQLite queue task.
type QueueTaskOutcome struct {
	TaskID        string             `json:"task_id"`
	ScopeKey      string             `json:"scope_key"`
	ProjectName   string             `json:"project_name"`
	ProjectRoot   string             `json:"project_root"`
	BundleID      string             `json:"bundle_id,omitempty"`
	FinalStatus   string             `json:"final_status"` // DONE | BLOCKED
	WorkerVerdict QueueWorkerVerdict `json:"worker_verdict"`
	VerifyPassed  bool               `json:"verify_passed"`
	VerifySummary string             `json:"verify_summary,omitempty"`
	CLIErrors     []CLIErrorRecord   `json:"cli_errors,omitempty"`
	ArtifactPath  string             `json:"artifact_path,omitempty"`
	FinishedAt    time.Time          `json:"finished_at"`
	ErrorDetail   string             `json:"error_detail,omitempty"`
}

// ErrQueueTaskAlreadyRunning is returned when a queue task is already IN_PROGRESS or terminal (VR-2).
var ErrQueueTaskAlreadyRunning = errors.New("queue task is already running or completed")

var cliErrLogMu sync.Mutex

// RecordCLIError appends one structured CLI error line to path (0600, thread-safe).
func RecordCLIError(path string, rec CLIErrorRecord) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if rec.Timestamp == "" {
		rec.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	if len(rec.Output) > 4000 {
		rec.Output = rec.Output[len(rec.Output)-4000:]
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}

	cliErrLogMu.Lock()
	defer cliErrLogMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// ReadRecentCLIErrors returns up to limit most recent CLI error records from path (oldest -> newest).
func ReadRecentCLIErrors(path string, limit int) ([]CLIErrorRecord, error) {
	if limit <= 0 {
		limit = 10
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var all []CLIErrorRecord
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec CLIErrorRecord
		if err := json.Unmarshal([]byte(line), &rec); err == nil {
			all = append(all, rec)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}

// QueueWorkerDispatcher connects Orchestrator task decisions to Engine's CLI-guided queue worker.
// DISPATCH_TASKS safely keeps tasks QUEUED in SQLite; EXECUTE_TASK launches the background worker.
type QueueWorkerDispatcher struct {
	engine *Engine
}

func NewQueueWorkerDispatcher(eng *Engine) *QueueWorkerDispatcher {
	return &QueueWorkerDispatcher{engine: eng}
}

func (d *QueueWorkerDispatcher) Dispatch(ctx context.Context, req orchestrator.HandoffRequest, node *orchestrator.NodeInfo, task orchestrator.TaskItem) (orchestrator.DispatchOutcome, error) {
	action := ""
	scopeKey := ""
	if req.Metadata != nil {
		action = req.Metadata["orchestrator_action"]
		scopeKey = req.Metadata["scope_key"]
	}
	target := task.TargetNode
	if target == "" && node != nil {
		target = node.Name
	}
	if target == "" {
		target = "dev-automation"
	}

	if action != "EXECUTE_TASK" {
		return orchestrator.DispatchOutcome{
			TaskID:  task.ID,
			Status:  "QUEUED",
			Summary: fmt.Sprintf("Queued task %q (order=%d, priority=P%d, node=%s). Use /run %s to execute.", task.Title, task.Order, task.Priority, target, task.ID),
		}, nil
	}

	if d.engine == nil {
		return orchestrator.DispatchOutcome{}, errors.New("queue worker engine unavailable")
	}
	if scopeKey == "" {
		scopeKey = fmt.Sprintf("chat:%s:%s", req.Channel, req.ChatID)
	}
	if d.engine.AsyncDispatch {
		started, err := d.engine.claimAndLaunchQueueTask(ctx, req.Channel, req.ChatID, scopeKey, task.ID)
		if err != nil {
			return orchestrator.DispatchOutcome{
				TaskID:  task.ID,
				Status:  "FAILED",
				Summary: err.Error(),
			}, err
		}
		if !started {
			return orchestrator.DispatchOutcome{
				TaskID:  task.ID,
				Status:  "ALREADY_RUNNING",
				Summary: fmt.Sprintf("Task %s is already running or finished.", task.ID),
			}, nil
		}
		return orchestrator.DispatchOutcome{
			TaskID:  task.ID,
			Status:  "STARTED",
			Summary: fmt.Sprintf("Launched CLI-guided worker for %s (%q) on node %s.", task.ID, task.Title, target),
		}, nil
	}

	outcome, err := d.engine.ExecuteQueueTask(ctx, req.Channel, req.ChatID, scopeKey, task.ID)
	if err != nil {
		return orchestrator.DispatchOutcome{
			TaskID:  task.ID,
			Status:  "FAILED",
			Summary: err.Error(),
		}, err
	}
	return orchestrator.DispatchOutcome{
		TaskID:  task.ID,
		Status:  outcome.FinalStatus,
		Summary: outcome.WorkerVerdict.Summary,
	}, nil
}

// SyncWorkspaceNodes auto-discovers dev-automation itself and sibling git/rd-project.yaml repositories,
// registering them in SQLite so the Orchestrator immediately sees all local workspace nodes.
func (e *Engine) SyncWorkspaceNodes(ctx context.Context) error {
	central := strings.TrimSpace(e.cfg.CentralRepoDir)
	if central == "" {
		return nil
	}
	absCentral, err := filepath.Abs(central)
	if err != nil {
		return err
	}

	candidates := []string{absCentral}
	parent := filepath.Dir(absCentral)
	if entries, rErr := os.ReadDir(parent); rErr == nil {
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			full := filepath.Join(parent, entry.Name())
			if full == absCentral {
				continue
			}
			if isProjectDirectory(full) {
				candidates = append(candidates, full)
			}
		}
	}

	for _, dir := range candidates {
		pc, hasCfg, loadErr := config.LoadProjectConfig(dir)
		if loadErr != nil {
			continue
		}
		cfgPath := ""
		if hasCfg {
			cfgPath = filepath.Join(dir, "rd-project.yaml")
		}
		_, _ = e.store.UpsertProject(ctx, store.Project{
			ID:          uuid.NewString(),
			Name:        pc.ProjectID,
			RootPath:    dir,
			RepoLockKey: pc.RepoLockKey,
			ConfigPath:  cfgPath,
		})
	}
	return nil
}

func isProjectDirectory(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "rd-project.yaml")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return true
	}
	return false
}

func queueCancelKey(scopeKey, taskID string) string {
	return scopeKey + "::" + taskID
}

func (e *Engine) registerActiveQueueCancel(scopeKey, taskID string, parentCtx context.Context) (context.Context, func()) {
	runCtx, cancel := context.WithCancel(parentCtx)
	token := uuid.NewString()
	ckey := queueCancelKey(scopeKey, taskID)

	e.mu.Lock()
	if e.activeQueueCancel == nil {
		e.activeQueueCancel = make(map[string]activeQueueEntry)
	}
	e.activeQueueCancel[ckey] = activeQueueEntry{token: token, cancel: cancel}
	e.mu.Unlock()

	cleanup := func() {
		cancel()
		e.mu.Lock()
		if cur, ok := e.activeQueueCancel[ckey]; ok && cur.token == token {
			delete(e.activeQueueCancel, ckey)
		}
		e.mu.Unlock()
	}
	return runCtx, cleanup
}

// claimAndLaunchQueueTask atomically claims the task AND registers its cancel handle BEFORE spawning the worker
// goroutine, eliminating the Claim <-> Cancel registration gap (Golden Set B #1).
func (e *Engine) claimAndLaunchQueueTask(ctx context.Context, channel, chatID, scopeKey, taskID string) (bool, error) {
	claimed, err := e.store.ClaimOrchestratorTask(ctx, scopeKey, taskID)
	if err != nil || !claimed {
		return claimed, err
	}
	runCtx, cleanup := e.registerActiveQueueCancel(scopeKey, taskID, context.Background())
	go func() {
		defer cleanup()
		_, _ = e.executeClaimedQueueTask(runCtx, channel, chatID, scopeKey, taskID)
	}()
	return true, nil
}

// LaunchQueueTask claims and runs ExecuteQueueTask asynchronously in a background goroutine.
func (e *Engine) LaunchQueueTask(channel, chatID, scopeKey, taskID string) {
	_, _ = e.claimAndLaunchQueueTask(context.Background(), channel, chatID, scopeKey, taskID)
}

// ExecuteQueueTask executes one SQLite queue task using the rd-harness CLI guidelines:
//  1. Atomically claims task (PENDING|BLOCKED -> IN_PROGRESS) and registers a tokenized cancel handle (/abort).
//  2. Acquires a context-cancellable per-repo lock and runs `rd-harness deliver --domain dev ... --json`.
//  3. Invokes the configured worker adapter (default codex/gpt-6-luna) with CLI guidelines.
//  4. Runs `rd-harness verify --mode fast --no-bundle --json` as the deterministic exit check.
//  5. Atomically transitions IN_PROGRESS -> DONE|BLOCKED (preserving CANCELLED), logs CLI errors, and notifies chat.
func (e *Engine) ExecuteQueueTask(ctx context.Context, channel, chatID, scopeKey, taskID string) (QueueTaskOutcome, error) {
	_ = e.SyncWorkspaceNodes(ctx)
	snap, err := e.orchestrator.SnapshotContext(ctx, channel, chatID)
	if err != nil {
		return QueueTaskOutcome{}, err
	}
	if scopeKey == "" {
		scopeKey = snap.Backlog.ScopeKey
	}
	task, err := selectQueueTask(snap.Backlog, taskID)
	if err != nil {
		return QueueTaskOutcome{}, err
	}
	claimed, err := e.store.ClaimOrchestratorTask(ctx, scopeKey, task.ID)
	if err != nil {
		return QueueTaskOutcome{}, err
	}
	if !claimed {
		return QueueTaskOutcome{}, fmt.Errorf("%w: %s (status=%s)", ErrQueueTaskAlreadyRunning, task.ID, task.Status)
	}
	runCtx, cleanup := e.registerActiveQueueCancel(scopeKey, task.ID, ctx)
	defer cleanup()
	return e.executeClaimedQueueTask(runCtx, channel, chatID, scopeKey, task.ID)
}

func (e *Engine) failClaimedEarly(channel, chatID, scopeKey, taskID string, err error) (QueueTaskOutcome, error) {
	outcome := QueueTaskOutcome{
		TaskID:      taskID,
		ScopeKey:    scopeKey,
		FinalStatus: "BLOCKED",
		ErrorDetail: err.Error(),
		FinishedAt:  time.Now().UTC(),
	}
	if errors.Is(err, context.Canceled) {
		outcome.ErrorDetail = "aborted by user"
	}
	updated, _ := e.store.TransitionOrchestratorTaskStatus(context.Background(), scopeKey, taskID, []string{"IN_PROGRESS"}, "BLOCKED")
	if !updated {
		outcome.FinalStatus = "CANCELLED"
	}
	e.notifyQueueOutcome(context.Background(), channel, chatID, outcome)
	return outcome, err
}

func (e *Engine) executeClaimedQueueTask(ctx context.Context, channel, chatID, scopeKey, taskID string) (QueueTaskOutcome, error) {
	if ctx.Err() != nil {
		return e.failClaimedEarly(channel, chatID, scopeKey, taskID, ctx.Err())
	}
	_ = e.SyncWorkspaceNodes(ctx)
	snap, err := e.orchestrator.SnapshotContext(ctx, channel, chatID)
	if err != nil {
		return e.failClaimedEarly(channel, chatID, scopeKey, taskID, err)
	}
	if scopeKey == "" {
		scopeKey = snap.Backlog.ScopeKey
	}

	task, err := selectQueueTask(snap.Backlog, taskID)
	if err != nil {
		return e.failClaimedEarly(channel, chatID, scopeKey, taskID, err)
	}
	// Early guard: if /cancel already transitioned this task out of IN_PROGRESS before worker started, exit immediately without running AI (Golden Set B LOW #1).
	if task.Status != "IN_PROGRESS" {
		return QueueTaskOutcome{
			TaskID:      task.ID,
			ScopeKey:    scopeKey,
			FinalStatus: task.Status,
			FinishedAt:  time.Now().UTC(),
		}, nil
	}

	proj, err := e.resolveQueueProject(ctx, task.TargetNode, snap.BoundNode)
	if err != nil {
		return e.failClaimedEarly(channel, chatID, scopeKey, task.ID, err)
	}

	unlock, lockErr := e.acquireQueueRepoLock(ctx, proj.RepoLockKey)
	if lockErr != nil {
		return e.failClaimedEarly(channel, chatID, scopeKey, task.ID, lockErr)
	}
	defer unlock()

	outcome := QueueTaskOutcome{
		TaskID:      task.ID,
		ScopeKey:    scopeKey,
		ProjectName: proj.Name,
		ProjectRoot: proj.RootPath,
		FinalStatus: "BLOCKED",
	}

	if ctx.Err() != nil {
		return e.failClaimedEarly(channel, chatID, scopeKey, task.ID, ctx.Err())
	}

	bin := e.resolveHarnessBinary()
	bundleID, deliveredMD, deliverErrRec := e.invokeCLIDeliver(ctx, bin, proj, task)
	outcome.BundleID = bundleID
	if deliverErrRec != nil {
		outcome.CLIErrors = append(outcome.CLIErrors, *deliverErrRec)
	}

	verdict, workerErr := e.runQueueWorkerAI(ctx, bin, proj, task, bundleID, deliveredMD)
	outcome.WorkerVerdict = verdict
	for _, ce := range verdict.CLIErrors {
		if strings.TrimSpace(ce) == "" {
			continue
		}
		rec := CLIErrorRecord{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			TaskID:    task.ID,
			Project:   proj.Name,
			Subcmd:    "worker-reported",
			Error:     ce,
		}
		_ = RecordCLIError(e.cfg.CLIErrorLogPath(), rec)
		outcome.CLIErrors = append(outcome.CLIErrors, rec)
	}

	var verifyOK bool
	var verifySummary string
	var verifyErrRec *CLIErrorRecord
	if ctx.Err() == nil {
		verifyOK, verifySummary, verifyErrRec = e.invokeCLIVerify(ctx, bin, proj, task)
		outcome.VerifyPassed = verifyOK
		outcome.VerifySummary = verifySummary
		if verifyErrRec != nil {
			outcome.CLIErrors = append(outcome.CLIErrors, *verifyErrRec)
		}
	}

	if ctx.Err() != nil {
		outcome.ErrorDetail = "aborted by user"
		outcome.FinalStatus = "BLOCKED"
		if workerErr == nil {
			workerErr = ctx.Err()
		}
	} else if workerErr != nil {
		outcome.ErrorDetail = workerErr.Error()
		outcome.FinalStatus = "BLOCKED"
	} else if verdict.Status == "DONE" && verifyOK {
		outcome.FinalStatus = "DONE"
	} else {
		outcome.FinalStatus = "BLOCKED"
	}
	outcome.FinishedAt = time.Now().UTC()

	// Only transition IN_PROGRESS -> FinalStatus so a concurrent /cancel (CANCELLED) is NEVER overwritten back to BLOCKED (Golden Set B #1).
	updated, _ := e.store.TransitionOrchestratorTaskStatus(context.Background(), scopeKey, task.ID, []string{"IN_PROGRESS"}, outcome.FinalStatus)
	if !updated {
		outcome.FinalStatus = "CANCELLED"
	}

	artPath := filepath.Join(e.cfg.RunsDir(), fmt.Sprintf("queue-%s-%s.json", sanitizeFileToken(task.ID), time.Now().UTC().Format("20060102-150405")))
	if wErr := runner.WriteAtomicJSON(artPath, outcome); wErr == nil {
		outcome.ArtifactPath = artPath
	}

	e.notifyQueueOutcome(context.Background(), channel, chatID, outcome)
	return outcome, workerErr
}

func selectQueueTask(bl orchestrator.BacklogSnapshot, taskID string) (orchestrator.TaskItem, error) {
	if trimmed := strings.TrimSpace(taskID); trimmed != "" {
		norm := orchestrator.NormalizeTaskID(trimmed)
		for _, t := range bl.Tasks {
			if t.ID == trimmed || (norm != "" && t.ID == norm) {
				return t, nil
			}
		}
		return orchestrator.TaskItem{}, fmt.Errorf("task %q not found in backlog %s", trimmed, bl.ScopeKey)
	}
	if bl.NextTask != nil && bl.NextTask.Status == "PENDING" {
		return *bl.NextTask, nil
	}
	resolvedSet := make(map[string]struct{}, len(bl.Tasks))
	for _, t := range bl.Tasks {
		if t.Status == "DONE" || t.Status == "CANCELLED" {
			resolvedSet[t.ID] = struct{}{}
		}
	}
	for _, t := range bl.Tasks {
		if t.Status != "PENDING" {
			continue
		}
		allDone := true
		for _, dep := range t.DependsOn {
			if _, ok := resolvedSet[strings.TrimSpace(dep)]; !ok {
				allDone = false
				break
			}
		}
		if allDone {
			return t, nil
		}
	}
	return orchestrator.TaskItem{}, errors.New("no runnable PENDING task in queue (all done, running, or blocked by dependencies)")
}

func (e *Engine) resolveQueueProject(ctx context.Context, targetNode string, bound *orchestrator.NodeInfo) (*store.Project, error) {
	if name := strings.TrimSpace(targetNode); name != "" {
		if p, err := e.store.GetProjectByName(ctx, name); err == nil {
			return p, nil
		}
	}
	if bound != nil && bound.Name != "" {
		if p, err := e.store.GetProjectByName(ctx, bound.Name); err == nil {
			return p, nil
		}
	}
	if e.cfg.CentralRepoDir != "" {
		if p, err := e.store.GetProjectByName(ctx, filepath.Base(e.cfg.CentralRepoDir)); err == nil {
			return p, nil
		}
		pc, _, _ := config.LoadProjectConfig(e.cfg.CentralRepoDir)
		return &store.Project{
			ID:          "central",
			Name:        pc.ProjectID,
			RootPath:    e.cfg.CentralRepoDir,
			RepoLockKey: pc.RepoLockKey,
		}, nil
	}
	return nil, errors.New("no target project registered or configured (set central_repo_dir or /bind a project)")
}

func (e *Engine) acquireQueueRepoLock(ctx context.Context, repoLockKey string) (func(), error) {
	if repoLockKey == "" {
		repoLockKey = "default"
	}
	e.mu.Lock()
	if e.queueRepoLocks == nil {
		e.queueRepoLocks = make(map[string]chan struct{})
	}
	sem, ok := e.queueRepoLocks[repoLockKey]
	if !ok {
		sem = make(chan struct{}, 1)
		e.queueRepoLocks[repoLockKey] = sem
	}
	e.mu.Unlock()

	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *Engine) resolveHarnessBinary() string {
	if strings.TrimSpace(e.HarnessBinary) != "" {
		return strings.TrimSpace(e.HarnessBinary)
	}
	candidate := filepath.Join(e.cfg.RuntimeDir, "bin", "rd-harness")
	if st, err := os.Stat(candidate); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
		return candidate
	}
	if exe, err := os.Executable(); err == nil && strings.Contains(filepath.Base(exe), "rd-harness") {
		return exe
	}
	return "rd-harness"
}

func (e *Engine) invokeCLIDeliver(ctx context.Context, bin string, proj *store.Project, task orchestrator.TaskItem) (string, string, *CLIErrorRecord) {
	args := []string{
		"deliver",
		"--domain", "dev",
		"--project", proj.Name,
		"--project-path", proj.RootPath,
		"--query", task.Title,
		"--detail", "compact",
		"--json",
	}
	out, err := runner.RunCommandCombined(ctx, proj.RootPath, bin, args, nil, 30*time.Second)
	if err != nil {
		rec := CLIErrorRecord{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			TaskID:    task.ID,
			Project:   proj.Name,
			Subcmd:    "deliver",
			Args:      args,
			Error:     err.Error(),
			Output:    strings.TrimSpace(out),
		}
		_ = RecordCLIError(e.cfg.CLIErrorLogPath(), rec)
		return "", "", &rec
	}

	var bundle struct {
		BundleID         string `json:"bundle_id"`
		ComposedMarkdown string `json:"composed_markdown"`
	}
	jsonStr, extractErr := executor.ExtractJSONObject(out)
	if extractErr != nil || json.Unmarshal([]byte(jsonStr), &bundle) != nil {
		errMsg := "invalid JSON returned by rd-harness deliver"
		if extractErr != nil {
			errMsg = extractErr.Error()
		}
		rec := CLIErrorRecord{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			TaskID:    task.ID,
			Project:   proj.Name,
			Subcmd:    "deliver",
			Args:      args,
			Error:     errMsg,
			Output:    strings.TrimSpace(out),
		}
		_ = RecordCLIError(e.cfg.CLIErrorLogPath(), rec)
		return "", "", &rec
	}
	return bundle.BundleID, bundle.ComposedMarkdown, nil
}

func (e *Engine) invokeCLIVerify(ctx context.Context, bin string, proj *store.Project, task orchestrator.TaskItem) (bool, string, *CLIErrorRecord) {
	args := []string{
		"verify",
		"--project", proj.Name,
		"--project-path", proj.RootPath,
		"--mode", "fast",
		"--no-bundle",
		"--json",
	}
	out, err := runner.RunCommandCombined(ctx, proj.RootPath, bin, args, nil, e.cfg.StepTimeout())

	var parsed struct {
		Summary string `json:"summary"`
		Checks  *struct {
			AllPassed bool `json:"all_passed"`
		} `json:"checks"`
	}
	if jsonStr, exErr := executor.ExtractJSONObject(out); exErr == nil {
		_ = json.Unmarshal([]byte(jsonStr), &parsed)
	}

	if err != nil {
		rec := CLIErrorRecord{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			TaskID:    task.ID,
			Project:   proj.Name,
			Subcmd:    "verify",
			Args:      args,
			Error:     err.Error(),
			Output:    strings.TrimSpace(out),
		}
		_ = RecordCLIError(e.cfg.CLIErrorLogPath(), rec)
		summary := parsed.Summary
		if summary == "" {
			summary = fmt.Sprintf("rd-harness verify failed: %v", err)
		}
		return false, summary, &rec
	}

	if parsed.Checks != nil {
		return parsed.Checks.AllPassed, parsed.Summary, nil
	}
	return true, parsed.Summary, nil
}

func (e *Engine) runQueueWorkerAI(ctx context.Context, bin string, proj *store.Project, task orchestrator.TaskItem, bundleID, deliveredMD string) (QueueWorkerVerdict, error) {
	binding := e.cfg.Conversation.Worker
	if binding.Adapter == "" {
		binding = config.RoleModel{Adapter: "codex", Model: "gpt-6-luna"}
	}
	execAdapter, err := e.registry.Get(binding.Adapter)
	if err != nil {
		return QueueWorkerVerdict{Status: "BLOCKED", Summary: err.Error()}, err
	}

	var prompt strings.Builder
	prompt.WriteString(fmt.Sprintf("Target Project: %s (%s)\nTask ID: %s\nPriority: P%d | Order: %d\nTask Title: %s\n",
		proj.Name, proj.RootPath, task.ID, task.Priority, task.Order, task.Title))
	if bundleID != "" {
		prompt.WriteString(fmt.Sprintf("Delivered Skill Bundle ID: %s\n", bundleID))
	}
	prompt.WriteString("\n=== Mandatory rd-harness CLI Guidelines ===\n")
	prompt.WriteString(fmt.Sprintf("- Harness CLI binary: `%s`\n", bin))
	prompt.WriteString(fmt.Sprintf("- Load reference docs on demand via: `%s ref --skill <name> --file <references/...>`\n", bin))
	prompt.WriteString(fmt.Sprintf("- Run mechanical verification via: `%s verify --project %s --project-path %s --mode fast --no-bundle --json`\n", bin, proj.Name, proj.RootPath))
	prompt.WriteString(fmt.Sprintf("- Report any skill gaps via: `%s evolve report ...` (do NOT push/merge git remotes without explicit human approval)\n", bin))
	prompt.WriteString("- If any rd-harness CLI command fails, record the exact command and error inside `cli_errors` in your JSON output.\n")

	if strings.TrimSpace(deliveredMD) != "" {
		prompt.WriteString("\n=== Delivered Skill Playbook (from rd-harness deliver) ===\n")
		prompt.WriteString(deliveredMD)
		prompt.WriteString("\n")
	}

	req := executor.Request{
		WorkDir:      proj.RootPath,
		SystemPrompt: "You are an autonomous Queue Execution Worker inside rd-harness. Follow the delivered skill playbook and rd-harness CLI guidelines strictly. Keep changes focused on the assigned task, run verification, never push/merge without approval, and record any CLI errors encountered.",
		Prompt:       prompt.String(),
		Mode:         executor.ModeWorkspaceWrite,
		JSONSchema:   QueueWorkerSchema,
		Timeout:      e.cfg.StepTimeout(),
		Model:        binding.Model,
		ExtraEnv:     e.extraEnvForAdapter(execAdapter.Name()),
	}

	var verdict QueueWorkerVerdict
	_, _, runErr := e.runStructuredWithRetry(ctx, execAdapter, req, &verdict)
	if runErr != nil {
		return QueueWorkerVerdict{Status: "BLOCKED", Summary: runErr.Error()}, runErr
	}
	return verdict, nil
}

func (e *Engine) notifyQueueOutcome(ctx context.Context, channel, chatID string, outcome QueueTaskOutcome) {
	if channel == "" || chatID == "" {
		return
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[Queue Worker: %s] Task `%s` (%s)\n", outcome.FinalStatus, outcome.TaskID, outcome.ProjectName))
	if outcome.BundleID != "" {
		b.WriteString(fmt.Sprintf("- Skill Bundle: `%s`\n", outcome.BundleID))
	}
	if outcome.WorkerVerdict.Summary != "" {
		b.WriteString(fmt.Sprintf("- Summary: %s\n", outcome.WorkerVerdict.Summary))
	}
	if len(outcome.WorkerVerdict.ChangedFiles) > 0 {
		b.WriteString(fmt.Sprintf("- Changed Files: %s\n", strings.Join(outcome.WorkerVerdict.ChangedFiles, ", ")))
	}
	b.WriteString(fmt.Sprintf("- CLI Verify: passed=%v", outcome.VerifyPassed))
	if outcome.VerifySummary != "" {
		b.WriteString(fmt.Sprintf(" (%s)", outcome.VerifySummary))
	}
	b.WriteString("\n")
	if len(outcome.CLIErrors) > 0 {
		b.WriteString(fmt.Sprintf("- CLI Errors Logged (%d): %s\n", len(outcome.CLIErrors), e.cfg.CLIErrorLogPath()))
		for _, ce := range outcome.CLIErrors {
			b.WriteString(fmt.Sprintf("  * [%s] %s\n", ce.Subcmd, ce.Error))
		}
	}
	if outcome.ErrorDetail != "" {
		b.WriteString("- Error: " + outcome.ErrorDetail + "\n")
	}

	text := strings.TrimSpace(b.String())
	if e.store != nil && text != "" {
		metaBytes, _ := json.Marshal(map[string]any{
			"source":        "queue_worker",
			"task_id":       outcome.TaskID,
			"project":       outcome.ProjectName,
			"final_status":  outcome.FinalStatus,
			"verify_passed": outcome.VerifyPassed,
		})
		_, _ = e.store.AppendChatMessage(ctx, store.ChatMessage{
			Channel:      channel,
			ChatID:       chatID,
			UserID:       "queue-worker",
			Role:         "assistant",
			Content:      text,
			MetadataJSON: string(metaBytes),
		})
	}

	e.mu.Lock()
	notify := e.notify
	e.mu.Unlock()
	notify(ctx, OutgoingMessage{
		Channel:    channel,
		ChatID:     chatID,
		Text:       text,
		Attachment: outcome.ArtifactPath,
	})
}

func (e *Engine) handleRunTask(ctx context.Context, msg IncomingMessage, arg string) (OutgoingMessage, error) {
	_ = e.SyncWorkspaceNodes(ctx)
	snap, err := e.orchestrator.SnapshotContext(ctx, msg.Channel, msg.ChatID)
	if err != nil {
		return OutgoingMessage{}, err
	}
	taskID := strings.TrimSpace(arg)
	task, err := selectQueueTask(snap.Backlog, taskID)
	if err != nil {
		return OutgoingMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: fmt.Sprintf("Cannot run task: %v", err)}, nil
	}

	if e.AsyncDispatch {
		started, cErr := e.claimAndLaunchQueueTask(ctx, msg.Channel, msg.ChatID, snap.Backlog.ScopeKey, task.ID)
		if cErr != nil {
			return OutgoingMessage{}, cErr
		}
		if !started {
			return OutgoingMessage{
				Channel: msg.Channel,
				ChatID:  msg.ChatID,
				Text:    fmt.Sprintf("Task `%s` is already running or completed (status=%s).", task.ID, task.Status),
			}, nil
		}
		return OutgoingMessage{
			Channel: msg.Channel,
			ChatID:  msg.ChatID,
			Text:    fmt.Sprintf("Started CLI-guided worker for `%s` ([P%d] %s). Completion report will arrive asynchronously.", task.ID, task.Priority, task.Title),
		}, nil
	}

	outcome, runErr := e.ExecuteQueueTask(ctx, msg.Channel, msg.ChatID, snap.Backlog.ScopeKey, task.ID)
	if runErr != nil {
		if errors.Is(runErr, ErrQueueTaskAlreadyRunning) {
			return OutgoingMessage{
				Channel: msg.Channel,
				ChatID:  msg.ChatID,
				Text:    fmt.Sprintf("Task `%s` is already running or completed (status=%s).", task.ID, task.Status),
			}, nil
		}
		return OutgoingMessage{
			Channel: msg.Channel,
			ChatID:  msg.ChatID,
			Text:    fmt.Sprintf("Queue task `%s` failed: %v", task.ID, runErr),
		}, nil
	}
	return OutgoingMessage{
		Channel:    msg.Channel,
		ChatID:     msg.ChatID,
		Text:       fmt.Sprintf("Queue task `%s` finished with status `%s`: %s", outcome.TaskID, outcome.FinalStatus, outcome.WorkerVerdict.Summary),
		Attachment: outcome.ArtifactPath,
	}, nil
}

func (e *Engine) handleCancelTask(ctx context.Context, msg IncomingMessage, arg string) (OutgoingMessage, error) {
	target := strings.TrimSpace(arg)
	if target == "" {
		return OutgoingMessage{
			Channel: msg.Channel,
			ChatID:  msg.ChatID,
			Text:    "Usage: `/cancel <task-id>` or `/cancel all`",
		}, nil
	}
	snap, err := e.orchestrator.SnapshotContext(ctx, msg.Channel, msg.ChatID)
	if err != nil {
		return OutgoingMessage{}, err
	}
	scopeKey := snap.Backlog.ScopeKey
	if scopeKey == "" {
		scopeKey = fmt.Sprintf("chat:%s:%s", msg.Channel, msg.ChatID)
	}

	if strings.EqualFold(target, "all") {
		count, cErr := e.store.CancelRemainingOrchestratorTasks(ctx, scopeKey)
		if cErr != nil {
			return OutgoingMessage{}, cErr
		}
		return OutgoingMessage{
			Channel: msg.Channel,
			ChatID:  msg.ChatID,
			Text:    fmt.Sprintf("Cancelled %d pending/blocked task(s) in `%s`.", count, scopeKey),
		}, nil
	}

	// Resolve raw or normalized task ID before updating DB and signalling active worker.
	resolvedID := target
	if matched, mErr := selectQueueTask(snap.Backlog, target); mErr == nil {
		resolvedID = matched.ID
	}

	// Mark DB CANCELLED first so any cancelling worker sees CANCELLED and cannot overwrite it to BLOCKED (Golden Set B #1).
	if err := e.store.UpdateOrchestratorTaskStatus(ctx, scopeKey, resolvedID, "CANCELLED"); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return OutgoingMessage{
				Channel: msg.Channel,
				ChatID:  msg.ChatID,
				Text:    fmt.Sprintf("Task `%s` not found in `%s`.", target, scopeKey),
			}, nil
		}
		return OutgoingMessage{}, err
	}

	e.mu.Lock()
	if entry, ok := e.activeQueueCancel[queueCancelKey(scopeKey, resolvedID)]; ok {
		entry.cancel()
	}
	e.mu.Unlock()

	return OutgoingMessage{
		Channel: msg.Channel,
		ChatID:  msg.ChatID,
		Text:    fmt.Sprintf("Cancelled task `%s` in `%s`.", resolvedID, scopeKey),
	}, nil
}

func (e *Engine) handleCLIErrors(_ context.Context, msg IncomingMessage) (OutgoingMessage, error) {
	logPath := e.cfg.CLIErrorLogPath()
	recs, err := ReadRecentCLIErrors(logPath, 10)
	if err != nil {
		return OutgoingMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: fmt.Sprintf("Failed to read CLI errors: %v", err)}, nil
	}
	if len(recs) == 0 {
		return OutgoingMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: fmt.Sprintf("No rd-harness CLI errors recorded (%s).", logPath)}, nil
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[Recent rd-harness CLI Errors: %d] (%s)\n", len(recs), logPath))
	for i, r := range recs {
		b.WriteString(fmt.Sprintf("%d. [%s][%s] task=%s project=%s: %s\n", i+1, r.Timestamp, r.Subcmd, r.TaskID, r.Project, r.Error))
	}
	return OutgoingMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: strings.TrimSpace(b.String())}, nil
}

func sanitizeFileToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "task"
	}
	return b.String()
}
