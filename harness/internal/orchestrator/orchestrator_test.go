package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

func TestOrchestratorDiscoversContextCalculatesRemainingWorkAndDispatches(t *testing.T) {
	root := t.TempDir()
	centralDir := filepath.Join(root, "dev-automation")
	skillDir := filepath.Join(centralDir, "skills", "design-feature-spec")
	_ = os.MkdirAll(skillDir, 0o755)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(`---
name: design-feature-spec
description: "[Stage 1] Decompose feature specs"
metadata:
  status: official
  stages: [stage-1]
  scopes: [core]
---
# Body
`), 0o644)

	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")
	cfg.CentralRepoDir = centralDir

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	proj, err := st.UpsertProject(ctx, store.Project{
		ID:          "p-1",
		Name:        "app-factory",
		RootPath:    filepath.Join(root, "app-factory"),
		RepoLockKey: "app-factory",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.BindChat(ctx, "telegram", "-100", proj.ID); err != nil {
		t.Fatal(err)
	}

	var capturedReq executor.Request
	anthropicMock := executor.NewMockAdapter("anthropic-api", func(_ context.Context, req executor.Request) (*executor.Response, error) {
		capturedReq = req
		// Deliberately return tasks unsorted and wrong remaining_count to verify deterministic normalization.
		return &executor.Response{
			Adapter: "anthropic-api",
			Structured: `{
				"action": "DISPATCH_TASKS",
				"summary": "Split auth work into 3 ordered steps",
				"selected_node": "app-factory",
				"selected_skills": ["design-feature-spec"],
				"tasks": [
					{"id": "T-3", "title": "Write tests", "priority": 2, "order": 3, "status": "PENDING"},
					{"id": "T-1", "title": "Inspect schema", "priority": 1, "order": 1, "status": "DONE"},
					{"id": "T-2", "title": "Implement API", "priority": 1, "order": 2, "status": "PENDING"}
				],
				"remaining_count": 99
			}`,
		}, nil
	})

	ctxReg := NewLocalContextRegistry(st, cfg.SkillsDir())
	svc := NewService(cfg, executor.NewRegistry(anthropicMock), ctxReg, nil)

	res, err := svc.HandleHandoff(ctx, HandoffRequest{
		Channel:          "telegram",
		ChatID:           "-100",
		UserID:           "tg:1",
		RawText:          "로그인 기능 구현 계획 짜줘",
		NormalizedIntent: "Plan and prioritize login feature implementation",
	})
	if err != nil {
		t.Fatalf("HandleHandoff failed: %v", err)
	}

	if capturedReq.Model != "claude-haiku-5-5" {
		t.Fatalf("expected orchestrator model claude-haiku-5-5, got %q", capturedReq.Model)
	}
	if !strings.Contains(capturedReq.SystemPrompt, "design-feature-spec") || !strings.Contains(capturedReq.SystemPrompt, "app-factory") {
		t.Fatalf("expected cacheable SystemPrompt to include discovered skill and node context, got:\n%s", capturedReq.SystemPrompt)
	}
	if res.AvailableNodes != 1 || res.AvailableSkills != 1 {
		t.Fatalf("expected 1 node and 1 skill discovered, got nodes=%d skills=%d", res.AvailableNodes, res.AvailableSkills)
	}
	if res.Backlog.TotalCount != 3 || res.Backlog.CompletedCount != 1 || res.Backlog.RemainingCount != 2 {
		t.Fatalf("unexpected backlog counts: %+v", res.Backlog)
	}
	if res.Backlog.NextTask == nil || res.Backlog.NextTask.ID != "T-2" {
		t.Fatalf("expected next task T-2, got %+v", res.Backlog.NextTask)
	}
	if len(res.Dispatches) != 1 || res.Dispatches[0].TaskID != "T-2" || res.Dispatches[0].Status != "QUEUED" {
		t.Fatalf("expected T-2 dispatched as QUEUED, got %+v", res.Dispatches)
	}
}

// Verifies VR-1 & VR-2 (B-08): Queue persists in SQLite across Service restarts, and a partial turn-2 response
// merges new tasks by ID onto persisted tasks instead of wiping the previous backlog.
func TestOrchestratorPersistsQueueAcrossRestartAndMergesPartialTurns(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	p, err := st.UpsertProject(ctx, store.Project{ID: "p1", Name: "app-automation", RootPath: filepath.Join(root, "app-automation"), RepoLockKey: "app-automation"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.CreateRun(ctx, store.Run{ID: "run-active-1", ProjectID: p.ID, Title: "OAuth setup", State: store.StatePlanning})

	// Turn 1: creates T-1 and T-2
	mock1 := executor.NewMockAdapter("anthropic-api", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
		return &executor.Response{
			Adapter: "anthropic-api",
			Structured: `{
				"action": "DISPATCH_TASKS",
				"summary": "Initial plan",
				"selected_node": "app-automation",
				"selected_skills": [],
				"tasks": [
					{"id": "T-1", "title": "Schema design", "priority": 1, "order": 1, "status": "PENDING"},
					{"id": "T-2", "title": "API endpoint", "priority": 2, "order": 2, "status": "PENDING", "depends_on": ["T-1"]}
				],
				"remaining_count": 2
			}`,
		}, nil
	})
	svc1 := NewService(cfg, executor.NewRegistry(mock1), NewLocalContextRegistry(st, ""), nil)
	if _, err := svc1.HandleHandoff(ctx, HandoffRequest{
		Channel: "telegram", ChatID: "hub-1", UserID: "u1", RawText: "작업 정리해줘", NormalizedIntent: "plan work",
	}); err != nil {
		t.Fatalf("turn 1 failed: %v", err)
	}

	// Simulate process restart: brand-new Service instance backed by the same SQLite store
	var turn2Prompt string
	mock2 := executor.NewMockAdapter("anthropic-api", func(_ context.Context, req executor.Request) (*executor.Response, error) {
		turn2Prompt = req.Prompt
		// Partial response: returns ONLY T-3 (omits T-1 and T-2)
		return &executor.Response{
			Adapter: "anthropic-api",
			Structured: `{
				"action": "DISPATCH_TASKS",
				"summary": "Added follow-up task",
				"selected_node": "app-automation",
				"selected_skills": [],
				"tasks": [
					{"id": "T-3", "title": "Write smoke test", "priority": 3, "order": 3, "status": "PENDING", "depends_on": ["T-2"]}
				],
				"remaining_count": 1
			}`,
		}, nil
	})
	svc2 := NewService(cfg, executor.NewRegistry(mock2), NewLocalContextRegistry(st, ""), nil)

	// Before turn 2 runs, SnapshotContext already restores T-1 & T-2 from SQLite (VR-1) + active thread card
	snapBefore, err := svc2.SnapshotContext(ctx, "telegram", "hub-1")
	if err != nil {
		t.Fatal(err)
	}
	if snapBefore.Backlog.TotalCount != 2 || snapBefore.Backlog.RemainingCount != 2 {
		t.Fatalf("VR-1 violation: expected 2 persisted tasks after restart, got %+v", snapBefore.Backlog)
	}
	if len(snapBefore.ActiveThreads) != 1 || snapBefore.ActiveThreads[0].RunID != "run-active-1" {
		t.Fatalf("expected active thread card run-active-1 in ContextSnapshot, got %+v", snapBefore.ActiveThreads)
	}

	// Turn 2 merges T-3 onto persisted T-1, T-2 without losing them (VR-2)
	res2, err := svc2.HandleHandoff(ctx, HandoffRequest{
		Channel: "telegram", ChatID: "hub-1", UserID: "u1", RawText: "스모크 테스트도 추가해줘", NormalizedIntent: "add smoke test",
	})
	if err != nil {
		t.Fatalf("turn 2 failed: %v", err)
	}
	if !strings.Contains(turn2Prompt, "run-active-1") || !strings.Contains(turn2Prompt, "Schema design") {
		t.Fatalf("expected turn 2 orchestrator prompt to include active thread card and persisted backlog:\n%s", turn2Prompt)
	}
	if res2.Backlog.TotalCount != 3 || res2.Backlog.RemainingCount != 3 {
		t.Fatalf("VR-2 violation: expected 3 merged tasks (T-1, T-2, T-3), got %+v", res2.Backlog)
	}
	if res2.Backlog.NextTask == nil || res2.Backlog.NextTask.ID != "T-1" {
		t.Fatalf("expected runnable next task T-1, got %+v", res2.Backlog.NextTask)
	}
}

// Verifies VR-4 (B-08): DependsOn blocks premature selection of dependent tasks and circular dependencies never hang/panic.
func TestOrchestratorDependsOnGatingAndCircularSafety(t *testing.T) {
	// T-2 has higher priority/order than T-1, but depends on T-1 (not DONE yet) -> T-1 MUST be selected first.
	bl := computeBacklog("scope-1", []TaskItem{
		{ID: "T-2", Title: "Deploy", Priority: 1, Order: 1, Status: "PENDING", DependsOn: []string{"T-1"}},
		{ID: "T-1", Title: "Build", Priority: 2, Order: 2, Status: "PENDING"},
	}, nil)
	if bl.NextTask == nil || bl.NextTask.ID != "T-1" {
		t.Fatalf("VR-4 violation: expected T-1 before dependent T-2, got %+v", bl.NextTask)
	}

	// Once T-1 is marked DONE, T-2 becomes runnable.
	bl2 := computeBacklog("scope-1", []TaskItem{
		{ID: "T-1", Title: "Build", Priority: 2, Order: 2, Status: "DONE"},
	}, bl.Tasks)
	if bl2.NextTask == nil || bl2.NextTask.ID != "T-2" || bl2.RemainingCount != 1 {
		t.Fatalf("VR-4 violation: expected T-2 runnable after T-1 DONE, got %+v", bl2)
	}

	// Circular dependency A <-> B: must terminate safely with NextTask == nil and RemainingCount == 2.
	blCycle := computeBacklog("scope-cycle", []TaskItem{
		{ID: "A", Title: "Task A", Priority: 1, Order: 1, Status: "PENDING", DependsOn: []string{"B"}},
		{ID: "B", Title: "Task B", Priority: 1, Order: 2, Status: "PENDING", DependsOn: []string{"A"}},
	}, nil)
	if blCycle.NextTask != nil || blCycle.RemainingCount != 2 {
		t.Fatalf("VR-4 violation: circular dependency should yield nil NextTask & RemainingCount=2, got %+v", blCycle)
	}
}

// Verifies VR-1: Overly long ASCII and Korean task IDs are deterministically normalized to <=32-byte ASCII slugs
// (preserving dependency links) so Telegram callback_data ("/run " + id) never exceeds 64 UTF-8 bytes.
func TestComputeBacklogNormalizesLongKoreanTaskIDs(t *testing.T) {
	longASCII := "dev-automation-very-long-readonly-rd-harness-verification-task-identifier-001"
	koreanID := "한글-작업-식별자-매우긴이름-테스트-002"

	bl := computeBacklog("chat:telegram:1", []TaskItem{
		{ID: longASCII, Title: "First task", Priority: 1, Order: 1, Status: "DONE"},
		{ID: koreanID, Title: "Second task", Priority: 2, Order: 2, Status: "PENDING", DependsOn: []string{longASCII}},
		{ID: "T-short_1", Title: "Short ID preserved", Priority: 3, Order: 3, Status: "PENDING"},
	}, nil)

	if len(bl.Tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(bl.Tasks))
	}
	for _, task := range bl.Tasks {
		if len(task.ID) == 0 || len(task.ID) > maxNormalizedTaskIDBytes {
			t.Fatalf("VR-1 violation: task ID %q has %d bytes (> %d)", task.ID, len(task.ID), maxNormalizedTaskIDBytes)
		}
		if len("/run "+task.ID) > 64 {
			t.Fatalf("VR-1 violation: callback_data '/run %s' exceeds 64 bytes", task.ID)
		}
	}
	if bl.Tasks[2].ID != "T-short_1" {
		t.Fatalf("expected short ASCII ID preserved unchanged, got %q", bl.Tasks[2].ID)
	}
	// Dependency on longASCII must still resolve to DONE so koreanID becomes NextTask.
	if bl.NextTask == nil || bl.NextTask.Title != "Second task" {
		t.Fatalf("VR-1 violation: normalized dependency failed to unlock Second task, NextTask=%+v", bl.NextTask)
	}
}

// Verifies VR-8 & VR-10:
//  1. Semi-static node/skill catalog is placed in SystemPrompt (cacheable), while volatile backlog stays in Prompt.
//  2. CANCELLED tasks are terminal and excluded from RemainingCount and NextTask.
func TestOrchestratorPromptCacheSplitAndCancelledStatus(t *testing.T) {
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = t.TempDir()

	var capturedSys, capturedPrompt string
	reg := executor.NewRegistry(
		executor.NewMockAdapter("anthropic-api", func(_ context.Context, req executor.Request) (*executor.Response, error) {
			capturedSys = req.SystemPrompt
			capturedPrompt = req.Prompt
			return &executor.Response{
				Adapter: "anthropic-api",
				Structured: `{
					"action": "DISPATCH_TASKS",
					"summary": "Cancelled T-1 and kept T-2",
					"selected_node": "dev-automation",
					"selected_skills": ["eval-senior-quality-gate"],
					"tasks": [
						{"id": "T-1", "title": "Drop me", "priority": 1, "order": 1, "status": "CANCELLED"},
						{"id": "T-2", "title": "Keep me", "priority": 2, "order": 2, "status": "PENDING"}
					],
					"remaining_count": 1,
					"next_task_id": "T-2"
				}`,
			}, nil
		}),
	)

	ctxReg := &stubContextRegistry{
		nodes:  []NodeInfo{{ID: "n1", Name: "dev-automation", RootPath: "/tmp/dev-automation"}},
		skills: []SkillSummary{{Name: "eval-senior-quality-gate", Description: "Golden Set B reviewer"}},
	}
	svc := NewService(cfg, reg, ctxReg, nil)
	res, err := svc.HandleHandoff(context.Background(), HandoffRequest{
		Channel:          "telegram",
		ChatID:           "hub-1",
		UserID:           "tg:1",
		RawText:          "T-1 취소하고 T-2 남겨줘",
		NormalizedIntent: "cancel T-1",
	})
	if err != nil {
		t.Fatalf("HandleHandoff failed: %v", err)
	}
	if !strings.Contains(capturedSys, "eval-senior-quality-gate") || !strings.Contains(capturedSys, "dev-automation") {
		t.Fatalf("VR-8 violation: static skill/node catalog missing from SystemPrompt:\n%s", capturedSys)
	}
	if strings.Contains(capturedPrompt, "eval-senior-quality-gate") {
		t.Fatalf("VR-8 violation: static skill catalog leaked into volatile Prompt:\n%s", capturedPrompt)
	}
	if res.Backlog.RemainingCount != 1 || res.Backlog.CompletedCount != 0 || res.Backlog.NextTask == nil || res.Backlog.NextTask.ID != "T-2" {
		t.Fatalf("VR-10 violation: CANCELLED task should be excluded from RemainingCount and NextTask: %+v", res.Backlog)
	}
}

type stubContextRegistry struct {
	nodes  []NodeInfo
	skills []SkillSummary
}

func (s *stubContextRegistry) ListNodes(_ context.Context) ([]NodeInfo, error) { return s.nodes, nil }
func (s *stubContextRegistry) ResolveBoundNode(_ context.Context, _, _ string) (*NodeInfo, error) {
	return nil, nil
}
func (s *stubContextRegistry) ListActiveThreads(_ context.Context) ([]ActiveThreadSummary, error) {
	return nil, nil
}
func (s *stubContextRegistry) ListSkills(_ context.Context) ([]SkillSummary, error) {
	return s.skills, nil
}

// Verifies Golden Set B #2 (CRITICAL): Concurrent DB transitions (DONE, CANCELLED, IN_PROGRESS) that happen
// while Haiku is thinking MUST NOT be overwritten back to PENDING by a stale Orchestrator snapshot.
func TestOrchestratorConcurrentStatusTransitionNotClobberedByStaleLLM(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	scopeKey := "chat:telegram:race-orch"
	if err := st.UpsertOrchestratorTasks(ctx, scopeKey, []store.OrchestratorTask{
		{TaskID: "T-1", Title: "Will finish", Priority: 1, Order: 1, Status: "PENDING"},
		{TaskID: "T-2", Title: "Will cancel", Priority: 2, Order: 2, Status: "PENDING"},
		{TaskID: "T-3", Title: "Will start", Priority: 3, Order: 3, Status: "PENDING"},
	}); err != nil {
		t.Fatal(err)
	}

	mock := executor.NewMockAdapter("anthropic-api", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
		// Simulate concurrent worker completion, fast-track /cancel, and atomic /run claim mid-LLM call
		_ = st.UpdateOrchestratorTaskStatus(ctx, scopeKey, "T-1", "DONE")
		_ = st.UpdateOrchestratorTaskStatus(ctx, scopeKey, "T-2", "CANCELLED")
		_, _ = st.ClaimOrchestratorTask(ctx, scopeKey, "T-3")

		// Stale LLM response returns all 3 as PENDING plus a new T-4
		return &executor.Response{
			Adapter: "anthropic-api",
			Structured: `{
				"action": "DISPATCH_TASKS",
				"summary": "Added T-4",
				"selected_node": "dev-automation",
				"selected_skills": [],
				"tasks": [
					{"id": "T-1", "title": "Will finish", "priority": 1, "order": 1, "status": "PENDING"},
					{"id": "T-2", "title": "Will cancel", "priority": 2, "order": 2, "status": "PENDING"},
					{"id": "T-3", "title": "Will start", "priority": 3, "order": 3, "status": "PENDING"},
					{"id": "T-4", "title": "Fresh task", "priority": 4, "order": 4, "status": "PENDING"}
				],
				"remaining_count": 4
			}`,
		}, nil
	})

	svc := NewService(cfg, executor.NewRegistry(mock), NewLocalContextRegistry(st, ""), nil)
	res, err := svc.HandleHandoff(ctx, HandoffRequest{
		Channel: "telegram", ChatID: "race-orch", UserID: "u1", RawText: "T-4 추가해줘", NormalizedIntent: "add T-4",
	})
	if err != nil {
		t.Fatalf("HandleHandoff failed: %v", err)
	}

	byID := map[string]string{}
	for _, tk := range res.Backlog.Tasks {
		byID[tk.ID] = tk.Status
	}
	if byID["T-1"] != "DONE" || byID["T-2"] != "CANCELLED" || byID["T-3"] != "IN_PROGRESS" || byID["T-4"] != "PENDING" {
		t.Fatalf("Golden Set B #2 violation: stale LLM overwrote concurrent statuses: %+v", byID)
	}
	if res.Backlog.NextTask == nil || res.Backlog.NextTask.ID != "T-4" {
		t.Fatalf("Golden Set B #3 violation: NextTask should skip IN_PROGRESS T-3 and select PENDING T-4, got %+v", res.Backlog.NextTask)
	}
}

// Verifies Golden Set B #3 (MEDIUM): CANCELLED predecessor unblocks downstream task, Order=0 defaults after existing
// orders (not before Order=1), and auto-IDs never collide with existing IDs.
func TestComputeBacklogEdgeCasesCancelledDepsAndOrdering(t *testing.T) {
	bl := computeBacklog("scope-edge", []TaskItem{
		{ID: "", Title: "Auto ID task", Priority: 0, Order: 0, Status: ""},
		{ID: "T-2", Title: "Downstream task", Priority: 2, Order: 2, Status: "PENDING", DependsOn: []string{"T-1"}},
		{ID: "T-1", Title: "Cancelled upstream", Priority: 1, Order: 1, Status: "CANCELLED"},
	}, nil)

	if len(bl.Tasks) != 3 {
		t.Fatalf("expected 3 unique tasks without ID collision, got %d: %+v", len(bl.Tasks), bl.Tasks)
	}
	if bl.Tasks[0].ID != "T-1" || bl.Tasks[1].ID != "T-2" {
		t.Fatalf("Golden Set B #3 violation: Order=0 task jumped ahead of Order=1/2: %+v", bl.Tasks)
	}
	if bl.NextTask == nil || bl.NextTask.ID != "T-2" {
		t.Fatalf("Golden Set B #3 violation: CANCELLED dependency T-1 should unblock T-2, got NextTask=%+v", bl.NextTask)
	}
}
