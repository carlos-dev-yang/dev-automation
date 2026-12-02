package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

func TestSyncWorkspaceNodesRegistersCentralAndSiblings(t *testing.T) {
	ctx := context.Background()
	eng, st, _, centralDir, projDir := setupTestEnv(t, nil, nil)

	if err := eng.SyncWorkspaceNodes(ctx); err != nil {
		t.Fatalf("SyncWorkspaceNodes failed: %v", err)
	}
	projects, err := st.ListProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 {
		t.Fatalf("expected 2 auto-registered projects (dev-automation + sample-proj), got %d: %+v", len(projects), projects)
	}
	names := map[string]string{}
	for _, p := range projects {
		names[p.Name] = p.RootPath
	}
	if names["dev-automation"] != centralDir || names["sample-proj"] != projDir {
		t.Fatalf("unexpected registered project roots: %+v", names)
	}
}

// Verifies CLI-guided QueueWorker:
//  1. Orchestrator EXECUTE_TASK launches worker via QueueWorkerDispatcher.
//  2. Worker runs `rd-harness deliver`, injects delivered skill bundle & CLI instructions into worker AI,
//     runs `rd-harness verify`, updates SQLite task status to DONE, and notifies chat asynchronously.
func TestQueueWorkerExecutesTaskWithCLIDeliverAndVerify(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, _ := setupTestEnv(t, nil, nil)

	stubDir := t.TempDir()
	cliLog := filepath.Join(stubDir, "cli.log")
	stubBin := filepath.Join(stubDir, "rd-harness")
	script := `#!/bin/sh
echo "$@" >> "` + cliLog + `"
case "$1" in
  deliver)
    printf '%s\n' '{"bundle_id":"bnd_test_1","composed_markdown":"# Delivered Playbook\\nFollow Go guardrails strictly."}'
    exit 0
    ;;
  verify)
    echo '{"mode":"fast","summary":"All checks passed","checks":{"all_passed":true}}'
    exit 0
    ;;
  *)
    echo "unexpected subcommand $1" >&2
    exit 2
    ;;
esac
`
	if err := os.WriteFile(stubBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	var workerPrompt string
	reg := executor.NewRegistry(
		executor.NewMockAdapter("codex", func(_ context.Context, req executor.Request) (*executor.Response, error) {
			if strings.Contains(req.SystemPrompt, "Queue Execution Worker") {
				workerPrompt = req.Prompt
				return &executor.Response{
					Adapter:    "codex",
					Structured: `{"status":"DONE","summary":"Implemented queue task","changed_files":["README.md"],"cli_commands_run":["rd-harness verify"],"cli_errors":[]}`,
				}, nil
			}
			if strings.Contains(req.SystemPrompt, "presenting an internal Orchestrator result") {
				return &executor.Response{Adapter: "codex", TextOutput: "작업을 시작했습니다."}, nil
			}
			return &executor.Response{
				Adapter:    "codex",
				Structured: `{"needs_orchestration":true,"normalized_intent":"run task T-1 now","project_hint":"sample-proj","direct_reply":""}`,
			}, nil
		}),
		executor.NewMockAdapter("anthropic-api", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
			return &executor.Response{
				Adapter: "anthropic-api",
				Structured: `{
					"action": "EXECUTE_TASK",
					"summary": "Execute T-1 on sample-proj",
					"selected_node": "sample-proj",
					"selected_skills": [],
					"tasks": [{"id": "T-1", "title": "Add health check", "priority": 1, "order": 1, "status": "PENDING", "target_node": "sample-proj"}],
					"remaining_count": 1,
					"next_task_id": "T-1"
				}`,
			}, nil
		}),
	)

	var mu sync.Mutex
	var notifications []OutgoingMessage
	eng := NewEngine(cfg, st, reg, func(_ context.Context, msg OutgoingMessage) {
		mu.Lock()
		notifications = append(notifications, msg)
		mu.Unlock()
	})
	eng.AsyncDispatch = false
	eng.HarnessBinary = stubBin

	out, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram",
		ChatID:  "hub-1",
		UserID:  "tg:1",
		Text:    "sample-proj에 헬스체크 추가 작업 지금 실행해줘",
	})
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}
	if out.Text == "" {
		t.Fatalf("expected non-empty reply")
	}

	if !strings.Contains(workerPrompt, "Delivered Playbook") || !strings.Contains(workerPrompt, "bnd_test_1") || !strings.Contains(workerPrompt, stubBin) {
		t.Fatalf("worker prompt missing delivered CLI skill bundle or CLI binary guidance:\n%s", workerPrompt)
	}

	loggedCLI, _ := os.ReadFile(cliLog)
	if !strings.Contains(string(loggedCLI), "deliver --domain dev") || !strings.Contains(string(loggedCLI), "verify --project sample-proj") {
		t.Fatalf("expected both rd-harness deliver and verify CLI invocations, got:\n%s", string(loggedCLI))
	}

	tasks, err := st.ListOrchestratorTasks(ctx, "chat:telegram:hub-1")
	if err != nil || len(tasks) != 1 || tasks[0].Status != "DONE" {
		t.Fatalf("expected SQLite task T-1 marked DONE, got tasks=%+v err=%v", tasks, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(notifications) != 1 || !strings.Contains(notifications[0].Text, "[Queue Worker: DONE]") {
		t.Fatalf("expected 1 async completion notification, got %+v", notifications)
	}

	// Verifies VR-7: Worker outcome is persisted into chat_messages so follow-up turns remember worker results.
	recentMsgs, err := st.ListRecentChatMessages(ctx, "telegram", "hub-1", 10)
	if err != nil {
		t.Fatalf("ListRecentChatMessages failed: %v", err)
	}
	foundWorkerMsg := false
	for _, m := range recentMsgs {
		if m.Role == "assistant" && m.UserID == "queue-worker" && strings.Contains(m.Content, "[Queue Worker: DONE]") {
			foundWorkerMsg = true
			break
		}
	}
	if !foundWorkerMsg {
		t.Fatalf("VR-7 violation: QueueWorker completion summary not persisted into chat_messages: %+v", recentMsgs)
	}
}

// Verifies CLI error recording: when rd-harness deliver or verify CLI fails, exact failures are logged
// to ~/.dev-automation/cli-errors.jsonl, exposed via /cli-errors, and task is marked BLOCKED.
func TestQueueWorkerRecordsCLIErrorsToJSONLAndCommand(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, _ := setupTestEnv(t, nil, nil)

	stubDir := t.TempDir()
	stubBin := filepath.Join(stubDir, "rd-harness")
	script := `#!/bin/sh
echo "broken flag in $1" >&2
exit 1
`
	if err := os.WriteFile(stubBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	reg := executor.NewRegistry(
		executor.NewMockAdapter("codex", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
			return &executor.Response{
				Adapter:    "codex",
				Structured: `{"status":"DONE","summary":"Edited code","changed_files":[],"cli_commands_run":[],"cli_errors":["rd-harness ref failed: 404"]}`,
			}, nil
		}),
	)

	eng := NewEngine(cfg, st, reg, nil)
	eng.AsyncDispatch = false
	eng.HarnessBinary = stubBin

	// Seed a pending task in SQLite queue
	if err := st.UpsertOrchestratorTasks(ctx, "chat:telegram:hub-err", []store.OrchestratorTask{
		{TaskID: "T-ERR", Title: "Fix parser", Priority: 1, Order: 1, Status: "PENDING", TargetNode: "sample-proj"},
	}); err != nil {
		t.Fatal(err)
	}

	out, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram",
		ChatID:  "hub-err",
		UserID:  "tg:1",
		Text:    "/run T-ERR",
	})
	if err != nil {
		t.Fatalf("/run failed: %v", err)
	}
	if !strings.Contains(out.Text, "BLOCKED") {
		t.Fatalf("expected BLOCKED when rd-harness verify fails, got %q", out.Text)
	}

	recs, err := ReadRecentCLIErrors(cfg.CLIErrorLogPath(), 10)
	if err != nil {
		t.Fatalf("ReadRecentCLIErrors failed: %v", err)
	}
	if len(recs) != 3 { // deliver error + worker-reported error + verify error
		t.Fatalf("expected 3 CLI error records (deliver, worker-reported, verify), got %d: %+v", len(recs), recs)
	}

	errCmdOut, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram",
		ChatID:  "hub-err",
		UserID:  "tg:1",
		Text:    "/cli-errors",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errCmdOut.Text, "[deliver]") || !strings.Contains(errCmdOut.Text, "[verify]") || !strings.Contains(errCmdOut.Text, "[worker-reported]") {
		t.Fatalf("expected /cli-errors output to list all 3 CLI error types, got:\n%s", errCmdOut.Text)
	}
}

// Verifies VR-2 & VR-3:
//  1. Concurrent /run on the same task starts at most 1 worker (atomic SQLite claim).
//  2. /abort cancels the active QueueWorker even in an unbound 1:N Telegram DM chat and marks the task BLOCKED.
func TestQueueWorkerDoubleRunRejectedAndAbortInUnboundChat(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, _ := setupTestEnv(t, nil, nil)

	stubDir := t.TempDir()
	stubBin := filepath.Join(stubDir, "rd-harness")
	script := `#!/bin/sh
case "$1" in
  deliver) printf '%s\n' '{"bundle_id":"bnd_abort","composed_markdown":"# Playbook"}' ; exit 0 ;;
  verify)  echo '{"mode":"fast","summary":"ok","checks":{"all_passed":true}}' ; exit 0 ;;
esac
`
	if err := os.WriteFile(stubBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	workerStarted := make(chan struct{})
	workerDone := make(chan struct{})
	var workerCalls atomic.Int32

	reg := executor.NewRegistry(
		executor.NewMockAdapter("codex", func(runCtx context.Context, _ executor.Request) (*executor.Response, error) {
			if workerCalls.Add(1) == 1 {
				close(workerStarted)
			}
			<-runCtx.Done()
			close(workerDone)
			return &executor.Response{Adapter: "codex"}, runCtx.Err()
		}),
	)

	eng := NewEngine(cfg, st, reg, nil)
	eng.AsyncDispatch = true
	eng.HarnessBinary = stubBin

	if err := st.UpsertOrchestratorTasks(ctx, "chat:telegram:unbound-dm", []store.OrchestratorTask{
		{TaskID: "T-LONG", Title: "Long worker task", Priority: 1, Order: 1, Status: "PENDING", TargetNode: "sample-proj"},
	}); err != nil {
		t.Fatal(err)
	}

	// First /run claims and starts worker asynchronously
	firstOut, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram",
		ChatID:  "unbound-dm",
		UserID:  "tg:1",
		Text:    "/run T-LONG",
	})
	if err != nil || !strings.Contains(firstOut.Text, "Started CLI-guided worker") {
		t.Fatalf("expected first /run to start worker, got text=%q err=%v", firstOut.Text, err)
	}

	// Immediate second /run must be rejected by atomic claim (VR-2)
	secondOut, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram",
		ChatID:  "unbound-dm",
		UserID:  "tg:1",
		Text:    "/run T-LONG",
	})
	if err != nil || !strings.Contains(secondOut.Text, "already running") {
		t.Fatalf("VR-2 violation: expected duplicate /run rejection, got text=%q err=%v", secondOut.Text, err)
	}

	select {
	case <-workerStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for worker to start")
	}

	// /abort in unbound chat must cancel active queue worker (VR-3)
	abortOut, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram",
		ChatID:  "unbound-dm",
		UserID:  "tg:1",
		Text:    "/abort",
	})
	if err != nil || !strings.Contains(abortOut.Text, "Aborted active queue worker") {
		t.Fatalf("VR-3 violation: expected /abort to cancel queue worker in unbound chat, got text=%q err=%v", abortOut.Text, err)
	}

	select {
	case <-workerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("VR-3 violation: worker context was not cancelled by /abort")
	}

	if got := workerCalls.Load(); got != 1 {
		t.Fatalf("VR-2 violation: expected exactly 1 worker invocation, got %d", got)
	}

	// Worker goroutine owns the IN_PROGRESS -> BLOCKED transition on shutdown; poll briefly until persisted.
	deadline := time.Now().Add(2 * time.Second)
	for {
		tasks, err := st.ListOrchestratorTasks(ctx, "chat:telegram:unbound-dm")
		if err == nil && len(tasks) == 1 && tasks[0].Status == "BLOCKED" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("VR-3 violation: expected aborted task marked BLOCKED after worker exit, got %+v err=%v", tasks, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Verifies Golden Set B #1 (CRITICAL): /cancel on an actively running IN_PROGRESS worker cancels its context
// and preserves CANCELLED in SQLite even after the dying worker finishes its exit cleanup.
func TestCancelRunningQueueWorkerPreservesCancelledStatus(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, _ := setupTestEnv(t, nil, nil)

	stubDir := t.TempDir()
	stubBin := filepath.Join(stubDir, "rd-harness")
	script := `#!/bin/sh
case "$1" in
  deliver) printf '%s\n' '{"bundle_id":"bnd_c","composed_markdown":"# Playbook"}' ; exit 0 ;;
  verify)  echo '{"mode":"fast","summary":"ok","checks":{"all_passed":true}}' ; exit 0 ;;
esac
`
	if err := os.WriteFile(stubBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	workerStarted := make(chan struct{})
	notifyDone := make(chan OutgoingMessage, 2)
	reg := executor.NewRegistry(
		executor.NewMockAdapter("codex", func(runCtx context.Context, _ executor.Request) (*executor.Response, error) {
			close(workerStarted)
			<-runCtx.Done()
			return &executor.Response{Adapter: "codex"}, runCtx.Err()
		}),
	)

	eng := NewEngine(cfg, st, reg, func(_ context.Context, msg OutgoingMessage) {
		notifyDone <- msg
	})
	eng.AsyncDispatch = true
	eng.HarnessBinary = stubBin

	if err := st.UpsertOrchestratorTasks(ctx, "chat:telegram:cancel-live", []store.OrchestratorTask{
		{TaskID: "T-RUN", Title: "Running task to cancel", Priority: 1, Order: 1, Status: "PENDING", TargetNode: "sample-proj"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram", ChatID: "cancel-live", UserID: "tg:1", Text: "/run T-RUN",
	}); err != nil {
		t.Fatal(err)
	}
	<-workerStarted

	// Cancel while actively running
	cancelOut, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram", ChatID: "cancel-live", UserID: "tg:1", Text: "/cancel T-RUN",
	})
	if err != nil || !strings.Contains(cancelOut.Text, "Cancelled task `T-RUN`") {
		t.Fatalf("expected /cancel T-RUN to succeed, got text=%q err=%v", cancelOut.Text, err)
	}

	// Wait for the dying worker to finish ALL exit cleanup & notification
	select {
	case msg := <-notifyDone:
		if !strings.Contains(msg.Text, "CANCELLED") {
			t.Fatalf("Golden Set B #1 violation: dying worker reported non-CANCELLED final status: %s", msg.Text)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for cancelled worker cleanup")
	}

	tasks, err := st.ListOrchestratorTasks(ctx, "chat:telegram:cancel-live")
	if err != nil || len(tasks) != 1 || tasks[0].Status != "CANCELLED" {
		t.Fatalf("Golden Set B #1 violation: dying worker overwrote CANCELLED status! got %+v err=%v", tasks, err)
	}
}

// Verifies VR-4 & Golden Set B #5: Engine.RecoverOnStartup resets orphaned IN_PROGRESS queue tasks
// in both chat:* and bound project:* scopes to BLOCKED and notifies their chat rooms.
func TestRecoverOrphanedQueueTasksOnStartup(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, projDir := setupTestEnv(t, nil, nil)

	proj, err := st.UpsertProject(ctx, store.Project{ID: "p-rec", Name: "sample-proj", RootPath: projDir, RepoLockKey: "sample-proj"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.BindChat(ctx, "telegram", "room-bound", proj.ID); err != nil {
		t.Fatal(err)
	}

	if err := st.UpsertOrchestratorTasks(ctx, "chat:telegram:room-crash", []store.OrchestratorTask{
		{TaskID: "T-CRASH", Title: "Interrupted task", Priority: 1, Order: 1, Status: "IN_PROGRESS", TargetNode: "sample-proj"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertOrchestratorTasks(ctx, "project:sample-proj", []store.OrchestratorTask{
		{TaskID: "T-PROJ", Title: "Bound project task", Priority: 1, Order: 1, Status: "IN_PROGRESS", TargetNode: "sample-proj"},
	}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var notices []OutgoingMessage
	eng := NewEngine(cfg, st, executor.NewRegistry(), func(_ context.Context, msg OutgoingMessage) {
		mu.Lock()
		notices = append(notices, msg)
		mu.Unlock()
	})

	if _, err := eng.RecoverOnStartup(ctx); err != nil {
		t.Fatalf("RecoverOnStartup failed: %v", err)
	}

	tasks, err := st.ListOrchestratorTasks(ctx, "chat:telegram:room-crash")
	if err != nil || len(tasks) != 1 || tasks[0].Status != "BLOCKED" {
		t.Fatalf("VR-4 violation: expected T-CRASH recovered to BLOCKED, got %+v err=%v", tasks, err)
	}
	projTasks, err := st.ListOrchestratorTasks(ctx, "project:sample-proj")
	if err != nil || len(projTasks) != 1 || projTasks[0].Status != "BLOCKED" {
		t.Fatalf("VR-4 violation: expected T-PROJ recovered to BLOCKED, got %+v err=%v", projTasks, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(notices) != 2 {
		t.Fatalf("VR-4/Golden Set B #5 violation: expected 2 recovery notices (chat + bound project), got %+v", notices)
	}
}

// Verifies VR-10: /cancel <task-id> and /cancel all transition queue tasks to CANCELLED and drop RemainingCount.
func TestCancelQueueTaskAndCancelAllCommand(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, _ := setupTestEnv(t, nil, nil)
	eng := NewEngine(cfg, st, executor.NewRegistry(), nil)

	if err := st.UpsertOrchestratorTasks(ctx, "chat:telegram:cancel-room", []store.OrchestratorTask{
		{TaskID: "T-1", Title: "One", Priority: 1, Order: 1, Status: "PENDING"},
		{TaskID: "T-2", Title: "Two", Priority: 2, Order: 2, Status: "BLOCKED"},
		{TaskID: "T-3", Title: "Done", Priority: 3, Order: 3, Status: "DONE"},
	}); err != nil {
		t.Fatal(err)
	}

	out1, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram", ChatID: "cancel-room", UserID: "tg:1", Text: "/cancel T-1",
	})
	if err != nil || !strings.Contains(out1.Text, "Cancelled task `T-1`") {
		t.Fatalf("VR-10 violation: /cancel T-1 failed: text=%q err=%v", out1.Text, err)
	}

	outAll, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram", ChatID: "cancel-room", UserID: "tg:1", Text: "/cancel all",
	})
	if err != nil || !strings.Contains(outAll.Text, "Cancelled 1") {
		t.Fatalf("VR-10 violation: /cancel all expected 1 remaining cancelled, got text=%q err=%v", outAll.Text, err)
	}

	tasksOut, err := eng.HandleMessage(ctx, IncomingMessage{
		Channel: "telegram", ChatID: "cancel-room", UserID: "tg:1", Text: "/tasks",
	})
	if err != nil || !strings.Contains(tasksOut.Text, "Remaining: 0 | Completed: 1 | Total: 3") {
		t.Fatalf("VR-10 violation: expected Remaining: 0 | Completed: 1 | Total: 3 after /cancel, got:\n%s", tasksOut.Text)
	}
}
