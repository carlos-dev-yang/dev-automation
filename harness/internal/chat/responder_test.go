package chat

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/orchestrator"
)

func TestResponderSeparatesChatModelAndOrchestratorModel(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")
	cfg.CentralRepoDir = filepath.Join(root, "dev-automation")

	var chatModels []string
	var orchModels []string

	codexMock := executor.NewMockAdapter("codex", func(_ context.Context, req executor.Request) (*executor.Response, error) {
		chatModels = append(chatModels, req.Model)
		if strings.Contains(req.SystemPrompt, "presenting an internal Orchestrator result") {
			return &executor.Response{
				Adapter:    "codex",
				SessionID:  "luna-sess-2",
				TextOutput: "작업 2건을 정리했고 남은 작업은 2건입니다. 1번 작업부터 진행할까요?",
			}, nil
		}
		if strings.Contains(req.Prompt, "안녕") {
			return &executor.Response{
				Adapter:    "codex",
				SessionID:  "luna-sess-1",
				Structured: `{"needs_orchestration":false,"normalized_intent":"greeting","direct_reply":"안녕하세요! 무엇을 도와드릴까요?"}`,
			}, nil
		}
		return &executor.Response{
			Adapter:    "codex",
			SessionID:  "luna-sess-2",
			Structured: `{"needs_orchestration":true,"normalized_intent":"Prioritize and run pending app tasks","project_hint":"app-factory"}`,
		}, nil
	})

	anthropicMock := executor.NewMockAdapter("anthropic-api", func(_ context.Context, req executor.Request) (*executor.Response, error) {
		orchModels = append(orchModels, req.Model)
		return &executor.Response{
			Adapter: "anthropic-api",
			Structured: `{
				"action": "DISPATCH_TASKS",
				"summary": "Ordered 2 tasks for app-factory",
				"selected_node": "app-factory",
				"selected_skills": ["design-feature-spec"],
				"tasks": [
					{"id": "T-1", "title": "Task A", "priority": 1, "order": 1, "status": "PENDING"},
					{"id": "T-2", "title": "Task B", "priority": 2, "order": 2, "status": "PENDING"}
				],
				"remaining_count": 2,
				"next_task_id": "T-1"
			}`,
		}, nil
	})

	reg := executor.NewRegistry(codexMock, anthropicMock)
	orch := orchestrator.NewService(cfg, reg, nil, nil)
	responder := NewResponder(cfg, reg, orch)

	ctx := context.Background()

	// 1. Trivial greeting stays on ChatResponder (gpt-6-luna) without waking Orchestrator.
	greetResp, err := responder.HandleChat(ctx, ChatRequest{
		Channel: "telegram",
		ChatID:  "-100",
		UserID:  "u1",
		Text:    "안녕",
	})
	if err != nil {
		t.Fatalf("greeting HandleChat failed: %v", err)
	}
	if greetResp.Orchestrated || greetResp.Text != "안녕하세요! 무엇을 도와드릴까요?" {
		t.Fatalf("unexpected direct greeting reply: %+v", greetResp)
	}
	if len(orchModels) != 0 {
		t.Fatalf("expected orchestrator not invoked for greeting, got %v", orchModels)
	}

	// 2. Actionable request routes: ChatResponder(gpt-6-luna) -> Orchestrator(claude-haiku) -> ChatResponder(gpt-6-luna).
	workResp, err := responder.HandleChat(ctx, ChatRequest{
		Channel: "telegram",
		ChatID:  "-100",
		UserID:  "u1",
		Text:    "app-factory 남은 작업 정리해서 우선순위대로 진행해줘",
	})
	if err != nil {
		t.Fatalf("work HandleChat failed: %v", err)
	}
	if !workResp.Orchestrated || workResp.Orchestration == nil {
		t.Fatalf("expected orchestrated response, got %+v", workResp)
	}
	if workResp.Orchestration.Backlog.RemainingCount != 2 {
		t.Fatalf("expected remaining_count=2, got %d", workResp.Orchestration.Backlog.RemainingCount)
	}
	if len(orchModels) != 1 || orchModels[0] != "claude-haiku-5-5" {
		t.Fatalf("expected orchestrator invoked once with claude-haiku-5-5, got %v", orchModels)
	}
	if len(chatModels) != 3 { // 1 greeting + 1 intake + 1 presentation
		t.Fatalf("expected 3 chat model calls, got %d (%v)", len(chatModels), chatModels)
	}
	for _, m := range chatModels {
		if m != "gpt-6-luna" {
			t.Fatalf("expected chat responder model gpt-6-luna, got %q", m)
		}
	}
}

// Verifies VR-7 (B-08): Intake runs stateless (SessionID=="") with sliding History so internal JSON schemas
// never pollute the Presentation session, while Orchestrator receives its dedicated OrchestratorHistory slice.
func TestResponderIsolatesIntakeSessionFromPresentationAndForwardsHistory(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")

	var intakeSession, presentationSession string
	var intakeHistLen, orchHistLen, presHistLen int

	codexMock := executor.NewMockAdapter("codex", func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "presenting an internal Orchestrator result") {
			presentationSession = req.SessionID
			presHistLen = len(req.History)
			return &executor.Response{Adapter: "codex", SessionID: "pres-sess-2", TextOutput: "정리 완료"}, nil
		}
		intakeSession = req.SessionID
		intakeHistLen = len(req.History)
		return &executor.Response{
			Adapter:    "codex",
			SessionID:  "intake-ephemeral-99",
			Structured: `{"needs_orchestration":true,"normalized_intent":"check backlog","project_hint":"","direct_reply":""}`,
		}, nil
	})
	anthropicMock := executor.NewMockAdapter("anthropic-api", func(_ context.Context, req executor.Request) (*executor.Response, error) {
		orchHistLen = len(req.History)
		return &executor.Response{
			Adapter:    "anthropic-api",
			Structured: `{"action":"REPORT_STATUS","summary":"ok","selected_node":"","selected_skills":[],"tasks":[],"remaining_count":0}`,
		}, nil
	})

	reg := executor.NewRegistry(codexMock, anthropicMock)
	orch := orchestrator.NewService(cfg, reg, nil, nil)
	responder := NewResponder(cfg, reg, orch)

	resp, err := responder.HandleChat(context.Background(), ChatRequest{
		Channel:   "telegram",
		ChatID:    "hub-1",
		UserID:    "u1",
		Text:      "진행 상황 어때?",
		SessionID: "pres-sess-1",
		History: []executor.ChatTurn{
			{Role: "user", Content: "m1"},
			{Role: "assistant", Content: "r1"},
			{Role: "user", Content: "m2"},
			{Role: "assistant", Content: "r2"},
		},
		OrchestratorHistory: []executor.ChatTurn{
			{Role: "user", Content: "m2"},
			{Role: "assistant", Content: "r2"},
		},
	})
	if err != nil {
		t.Fatalf("HandleChat failed: %v", err)
	}
	if intakeSession != "" {
		t.Fatalf("VR-7 violation: Intake must run stateless with empty SessionID, got %q", intakeSession)
	}
	if presentationSession != "pres-sess-1" {
		t.Fatalf("VR-7 violation: Presentation must reuse prior presentation SessionID pres-sess-1, got %q", presentationSession)
	}
	if resp.SessionID != "pres-sess-2" {
		t.Fatalf("expected updated presentation SessionID pres-sess-2, got %q", resp.SessionID)
	}
	if intakeHistLen != 4 || presHistLen != 0 || orchHistLen != 2 {
		t.Fatalf("VR-8 violation: expected history lengths (intake=4, resumed-pres=0, orch=2), got (%d, %d, %d)", intakeHistLen, presHistLen, orchHistLen)
	}

	// Fresh presentation session (SessionID=="") MUST receive the full sliding history (VR-8).
	_, err = responder.HandleChat(context.Background(), ChatRequest{
		Channel:   "telegram",
		ChatID:    "hub-1",
		UserID:    "u1",
		Text:      "새 세션 테스트",
		SessionID: "",
		History: []executor.ChatTurn{
			{Role: "user", Content: "m1"},
			{Role: "assistant", Content: "r1"},
		},
	})
	if err != nil {
		t.Fatalf("fresh HandleChat failed: %v", err)
	}
	if presHistLen != 2 {
		t.Fatalf("VR-8 violation: fresh presentation session should receive sliding history (len=2), got %d", presHistLen)
	}
}
