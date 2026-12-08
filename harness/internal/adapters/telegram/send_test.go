package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

var _ ports.ChannelSender = (*Client)(nil)

const fixtureToken = "123456:abcdefghijklmnopqrstuvwxyz0123456789"

func sendFixture() domain.ChannelDelivery {
	event := domain.EventNotice{RunID: "run-1", Sequence: 1, Kind: "run.accepted", EntityID: "run-1", CreatedAt: 1}
	identity := domain.ChannelIdentity{Channel: "telegram", AccountID: "123456", ConversationID: "-987654", ExternalActorID: "654321"}
	return domain.ChannelDelivery{ID: domain.ChannelDeliveryID(event.RunID, event.Sequence), Version: 2, OriginMessageKey: "origin", Binding: domain.ChannelBindingRecord{Command: domain.ChannelBindingCommand{CommandID: "bind", Identity: identity, ProjectID: "project", Enabled: true, Reason: "enrolled project room"}, Owner: "owner", Revision: 1, CreatedAt: 1}, Notice: domain.ChannelNotice{Event: event, RunVersion: 1, RunStatus: domain.RunPlanning, Goal: domain.GoalAnswer}, Status: "sending", ClaimID: "claim-1", DispatchBindingRevision: 1, CreatedAt: 1, UpdatedAt: 2}
}

func telegramFixtureClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c, err := New("123456", fixtureToken)
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = server.URL
	t.Cleanup(func() { c.Close() })
	return c
}

func writeBotIdentity(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"ok":true,"result":{"id":123456,"is_bot":true,"first_name":"fixture","extra_additive":true}}`)
}

func TestTelegramSendRequiresVerifiedBotAndUsesOnePlainMessageForFrozenNotice(t *testing.T) {
	var calls atomic.Int32
	c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/bot"+fixtureToken+"/") || r.URL.RawQuery != "" {
			t.Error("unexpected endpoint", r.Method)
		}
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			writeBotIdentity(w)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/sendMessage") {
			t.Error("unexpected method")
			w.WriteHeader(400)
			return
		}
		calls.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if body["chat_id"] != "-987654" || body["parse_mode"] != nil || body["allow_paid_broadcast"] != nil || body["reply_parameters"] != nil {
			t.Error("destination or capabilities changed", body)
		}
		text, ok := body["text"].(string)
		if !ok || !strings.Contains(text, "run-1") || !strings.Contains(text, "계획") || strings.Contains(text, fixtureToken) {
			t.Error("bad notice", text)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 77, "from": map[string]any{"id": 123456, "is_bot": true}, "chat": map[string]any{"id": -987654, "type": "supergroup"}, "text": text}})
	})
	delivery := sendFixture()
	if err := c.CheckDelivery(delivery); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal(err)
	}
	before, err := c.Send(t.Context(), delivery)
	if err != nil || before.Outcome != "not_sent" || before.FailureCode != "not_configured" || calls.Load() != 0 {
		t.Fatal(before, err, calls.Load())
	}
	if err := c.Verify(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckDelivery(delivery); err != nil {
		t.Fatal(err)
	}
	sent, err := c.Send(t.Context(), delivery)
	if err != nil || sent.Outcome != "sent" || sent.ExternalMessageID != "77" || sent.ClaimID != delivery.ClaimID || !sent.Valid() || calls.Load() != 1 {
		t.Fatal(sent, err, calls.Load())
	}
	delivery.Binding.Command.Identity.AccountID = "another-account"
	if _, err := c.Send(t.Context(), delivery); err == nil || calls.Load() != 1 {
		t.Fatal("wrong account sent", err)
	}
}

func TestTelegramSendSeparatesDefiniteRejectionFromUncertainDispatchWithoutRetry(t *testing.T) {
	for _, mode := range []string{"rate_limit", "rejected", "contradictory_error", "server_error", "malformed", "oversized", "foreign_message", "timeout", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			var writes, redirected atomic.Int32
			sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { redirected.Add(1); w.WriteHeader(500) }))
			defer sink.Close()
			c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/getMe") {
					writeBotIdentity(w)
					return
				}
				writes.Add(1)
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch mode {
				case "rate_limit":
					w.WriteHeader(429)
					fmt.Fprint(w, `{"ok":false,"error_code":429,"description":"private provider detail","parameters":{"retry_after":7}}`)
				case "rejected":
					w.WriteHeader(403)
					fmt.Fprint(w, `{"ok":false,"error_code":403,"description":"private provider detail"}`)
				case "contradictory_error":
					w.WriteHeader(429)
					fmt.Fprint(w, `{"ok":false,"error_code":429,"result":{"message_id":77},"parameters":{"retry_after":7}}`)
				case "server_error":
					w.WriteHeader(503)
					fmt.Fprint(w, `{"ok":false,"error_code":503}`)
				case "malformed":
					fmt.Fprint(w, `{"ok":true,"result":{}} {}`)
				case "oversized":
					fmt.Fprint(w, strings.Repeat("x", 128<<10))
				case "foreign_message":
					json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 77, "from": map[string]any{"id": 123456, "is_bot": true}, "chat": map[string]any{"id": -111, "type": "group"}, "text": body["text"]}})
				case "timeout":
					<-r.Context().Done()
				case "redirect":
					http.Redirect(w, r, sink.URL, http.StatusTemporaryRedirect)
				}
			})
			if err := c.Verify(t.Context()); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			result, err := c.Send(ctx, sendFixture())
			if err != nil || !result.Valid() || writes.Load() != 1 || redirected.Load() != 0 {
				t.Fatal(result, err, writes.Load(), redirected.Load())
			}
			if mode == "rate_limit" {
				if result.Outcome != "not_sent" || result.FailureCode != "rate_limited" || result.RetryAfterSeconds != 7 {
					t.Fatal(result)
				}
			} else if mode == "rejected" {
				if result.Outcome != "not_sent" || result.FailureCode != "provider_rejected" {
					t.Fatal(result)
				}
			} else if result.Outcome != "unknown" {
				t.Fatal("uncertain write called not-sent", result)
			}
		})
	}
}

func TestTelegramWrongBotCannotEnableSendingOrExposeTokenInFailures(t *testing.T) {
	c := telegramFixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"result":{"id":999,"is_bot":true}}`)
	})
	if err := c.Verify(t.Context()); err == nil || err.Error() != "telegram identity mismatch" || strings.Contains(err.Error(), fixtureToken) {
		t.Fatal(err)
	}
	result, err := c.Send(t.Context(), sendFixture())
	if err != nil || result.Outcome != "not_sent" || result.FailureCode != "not_configured" {
		t.Fatal(result, err)
	}
}

func TestTelegramCancelledBeforeDispatchDoesNotCallProvider(t *testing.T) {
	var writes atomic.Int32
	c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			writeBotIdentity(w)
			return
		}
		writes.Add(1)
		w.WriteHeader(500)
	})
	if err := c.Verify(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	result, err := c.Send(ctx, sendFixture())
	if err != nil || !result.Valid() || result.Outcome != "not_sent" || result.FailureCode != "cancelled_before_dispatch" || writes.Load() != 0 {
		t.Fatal(result, err, writes.Load())
	}
}

func TestTelegramNoticeKeepsResultAndCleanupSeparate(t *testing.T) {
	notice := sendFixture().Notice
	notice.RunStatus, notice.Goal, notice.FinalizationStatus = domain.RunDone, domain.GoalValidated, "blocked"
	text, err := renderNotice(notice)
	if err != nil || !strings.Contains(text, "검증 완료") || !strings.Contains(text, "정리: 조치 필요") || strings.Contains(text, "정리: 완료") {
		t.Fatal(text, err)
	}
	notice.RunStatus, notice.CancelRequested, notice.FinalizationStatus = domain.RunStopping, true, ""
	text, err = renderNotice(notice)
	if err != nil || !strings.Contains(text, "종료 확인 중") || strings.Contains(text, "취소 완료") {
		t.Fatal(text, err)
	}
}
