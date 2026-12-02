package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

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
