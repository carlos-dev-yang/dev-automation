package executor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnthropicAPIAdapterRequestCachingUsageAndErrors(t *testing.T) {
	var seenHeaders http.Header
	var seenBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHeaders = r.Header.Clone()
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		if r.Header.Get("x-api-key") == "bad-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "msg_01ABC",
			"type": "message",
			"role": "assistant",
			"content": [{"type": "text", "text": "{\"action\":\"REPORT_STATUS\",\"summary\":\"ok\"}"}],
			"usage": {
				"input_tokens": 1200,
				"cache_creation_input_tokens": 0,
				"cache_read_input_tokens": 900,
				"output_tokens": 85
			}
		}`))
	}))
	defer srv.Close()

	ctx := context.Background()

	// 1. Missing API key returns helpful error pointing to ~/.dev-automation/.env.
	emptyAdapter := NewAnthropicAPIAdapter("", srv.URL)
	if _, err := emptyAdapter.Run(ctx, Request{Prompt: "hi", Mode: ModeReadOnly}); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Fatalf("expected missing ANTHROPIC_API_KEY error, got %v", err)
	}

	// 2. Successful Messages API call with Prompt Caching and structured JSON output.
	adapter := NewAnthropicAPIAdapter("sk-ant-test-key", srv.URL)
	resp, err := adapter.Run(ctx, Request{
		SystemPrompt: "You are Central Orchestrator.",
		Prompt:       "Prioritize tasks",
		Mode:         ModeReadOnly,
		Model:        "claude-haiku-5-5",
		JSONSchema:   `{"type":"object"}`,
	})
	if err != nil {
		t.Fatalf("AnthropicAPIAdapter.Run failed: %v", err)
	}
	if seenHeaders.Get("x-api-key") != "sk-ant-test-key" || seenHeaders.Get("anthropic-version") != "2023-06-01" {
		t.Fatalf("unexpected headers: %+v", seenHeaders)
	}
	if seenBody["model"] != "claude-haiku-5-5" {
		t.Fatalf("expected model claude-haiku-5-5, got %v", seenBody["model"])
	}
	sysBlocks, ok := seenBody["system"].([]any)
	if !ok || len(sysBlocks) != 1 {
		t.Fatalf("expected 1 cached system block, got %#v", seenBody["system"])
	}
	blockMap := sysBlocks[0].(map[string]any)
	cc, _ := blockMap["cache_control"].(map[string]any)
	if cc["type"] != "ephemeral" {
		t.Fatalf("expected ephemeral cache_control on system block, got %#v", blockMap)
	}
	if resp.Structured != `{"action":"REPORT_STATUS","summary":"ok"}` {
		t.Fatalf("unexpected structured output: %q", resp.Structured)
	}
	if resp.Usage == nil || resp.Usage.InputTokens != 1200 || resp.Usage.CacheReadInputTokens != 900 || resp.Usage.OutputTokens != 85 {
		t.Fatalf("unexpected usage: %+v", resp.Usage)
	}

	// 3. Unauthorized API response surfaces structured Anthropic error message.
	badAdapter := NewAnthropicAPIAdapter("bad-key", srv.URL)
	if _, err := badAdapter.Run(ctx, Request{Prompt: "hi", Mode: ModeReadOnly}); err == nil || !strings.Contains(err.Error(), "authentication_error") {
		t.Fatalf("expected authentication_error, got %v", err)
	}

	// 4. ModeWorkspaceWrite is rejected explicitly.
	if _, err := adapter.Run(ctx, Request{Prompt: "edit file", Mode: ModeWorkspaceWrite}); err == nil {
		t.Fatalf("expected ModeWorkspaceWrite to be rejected by anthropic-api adapter")
	}
}

// Verifies VR-6: AnthropicAPIAdapter normalizes sliding History (drops leading assistant / empty turns,
// coalesces consecutive same-role turns) while preserving ephemeral Prompt Caching on the system block.
func TestAnthropicAPIAdapterMultiTurnSlidingHistoryAndCache(t *testing.T) {
	var seenBody struct {
		System []struct {
			Type         string `json:"type"`
			Text         string `json:"text"`
			CacheControl *struct {
				Type string `json:"type"`
			} `json:"cache_control"`
		} `json:"system"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_multi","type":"message","role":"assistant","content":[{"type":"text","text":"{\"action\":\"REPORT_STATUS\",\"summary\":\"ok\"}"}]}`))
	}))
	defer srv.Close()

	adapter := NewAnthropicAPIAdapter("sk-ant-test", srv.URL)
	_, err := adapter.Run(context.Background(), Request{
		SystemPrompt: "Central Orchestrator System Prompt",
		History: []ChatTurn{
			{Role: "assistant", Content: "orphaned leading assistant turn (must be dropped)"},
			{Role: "user", Content: "첫번째 질문"},
			{Role: "user", Content: "이어서 추가 질문"},
			{Role: "assistant", Content: "   "},
			{Role: "assistant", Content: "우선순위 정리했습니다"},
			{Role: "system", Content: "ignored role"},
		},
		Prompt:     "다음 작업 진행해줘",
		Mode:       ModeReadOnly,
		JSONSchema: `{"type":"object"}`,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if len(seenBody.System) != 1 || seenBody.System[0].CacheControl == nil || seenBody.System[0].CacheControl.Type != "ephemeral" {
		t.Fatalf("VR-6 violation: ephemeral prompt cache missing on system block: %+v", seenBody.System)
	}
	if len(seenBody.Messages) != 3 {
		t.Fatalf("VR-6 violation: expected 3 normalized alternating messages (user, assistant, user), got %d: %+v", len(seenBody.Messages), seenBody.Messages)
	}
	if seenBody.Messages[0].Role != "user" || !strings.Contains(seenBody.Messages[0].Content, "첫번째 질문") || !strings.Contains(seenBody.Messages[0].Content, "이어서 추가 질문") {
		t.Fatalf("expected coalesced first user turn, got %+v", seenBody.Messages[0])
	}
	if seenBody.Messages[1].Role != "assistant" || seenBody.Messages[1].Content != "우선순위 정리했습니다" {
		t.Fatalf("expected assistant turn, got %+v", seenBody.Messages[1])
	}
	if seenBody.Messages[2].Role != "user" || seenBody.Messages[2].Content != "다음 작업 진행해줘" {
		t.Fatalf("expected final user prompt turn, got %+v", seenBody.Messages[2])
	}
}
