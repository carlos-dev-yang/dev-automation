package telegram

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"net/http"
	"strings"
	"testing"
)

func replyFixture() domain.ChannelReply {
	d := sendFixture()
	return domain.ChannelReply{ID: domain.ChannelReplyID("source-key"), AccountID: d.Binding.Command.Identity.AccountID, UpdateSequence: 42, UpdateHash: "update-hash", SourceMessageKey: "source-key", SourceHash: "source-hash", Binding: d.Binding, Reason: "stale_target", Version: 2, Status: "sending", ClaimID: "reply-claim", DispatchBindingRevision: 1, CreatedAt: 1, UpdatedAt: 2}
}

func TestTelegramRefusalUsesBoundSourceAndOneSendWithoutEchoingInput(t *testing.T) {
	for _, mode := range []string{"sent", "rate_limit", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			writes := 0
			c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/getMe") {
					writeBotIdentity(w)
					return
				}
				writes++
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				text, ok := body["text"].(string)
				if !ok || !strings.Contains(text, "요청을 실행하지 않았습니다") || !strings.Contains(text, "최신") || body["chat_id"] != "-987654" || body["parse_mode"] != nil || body["reply_parameters"] != nil || body["protect_content"] != true {
					t.Error("unsafe refusal message", body)
				}
				if strings.Contains(text, "source-key") || strings.Contains(text, fixtureToken) {
					t.Error("internal identity/credential leaked")
				}
				w.Header().Set("Content-Type", "application/json")
				switch mode {
				case "rate_limit":
					w.WriteHeader(429)
					fmt.Fprint(w, `{"ok":false,"error_code":429,"parameters":{"retry_after":7}}`)
				case "unknown":
					w.WriteHeader(500)
					fmt.Fprint(w, `{"ok":false,"error_code":500}`)
				default:
					json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 99, "from": map[string]any{"id": 123456, "is_bot": true}, "chat": map[string]any{"id": -987654, "type": "supergroup"}, "text": text}})
				}
			})
			r := replyFixture()
			if err := c.CheckReply(r); !errors.Is(err, domain.ErrUnsupported) {
				t.Fatal(err)
			}
			if err := c.Verify(t.Context()); err != nil {
				t.Fatal(err)
			}
			result, err := c.SendReply(t.Context(), r)
			if err != nil || !result.Valid() || writes != 1 || result.ClaimID != r.ClaimID {
				t.Fatal(result, err, writes)
			}
			if mode == "sent" && result.Outcome != "sent" || mode == "rate_limit" && (result.Outcome != "not_sent" || result.RetryAfterSeconds != 7) || mode == "unknown" && result.Outcome != "unknown" {
				t.Fatal(result)
			}
			r.Binding.Command.Identity.AccountID = "other"
			if _, err := c.SendReply(t.Context(), r); err == nil || writes != 1 {
				t.Fatal("foreign reply sent", err, writes)
			}
		})
	}
}
