package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

const incomingText = `{"update_id":41,"message":{"message_id":17,"date":1700000000,"from":{"id":765,"is_bot":false},"chat":{"id":-987,"type":"supergroup"},"text":"/new 원문 유지","reply_to_message":{"message_id":16},"extra_additive":true}}`

func receiveClient(t *testing.T, payload string, inspect func(*http.Request)) *Client {
	t.Helper()
	c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			writeBotIdentity(w)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/getUpdates") {
			t.Error("unexpected provider action")
			w.WriteHeader(400)
			return
		}
		if inspect != nil {
			inspect(r)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, payload)
	})
	if err := c.Verify(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTelegramReceivePreservesOnlySafeFailurePolicy(t *testing.T) {
	for _, tc := range []struct {
		status int
		retry  int64
		code   string
	}{{429, 12, "rate_limited"}, {409, 0, "poll_conflict"}, {401, 0, "authentication_failed"}, {500, 0, "provider_unavailable"}} {
		c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/getMe") {
				writeBotIdentity(w)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			fmt.Fprintf(w, `{"ok":false,"error_code":%d,"description":"private source must not escape","parameters":{"retry_after":%d}}`, tc.status, tc.retry)
		})
		if err := c.Verify(t.Context()); err != nil {
			t.Fatal(err)
		}
		updates, err := c.Receive(t.Context(), 0)
		var policy *domain.ChannelPollFailure
		if len(updates) != 0 || !errors.As(err, &policy) || policy.Code != tc.code || policy.RetryAfterSeconds != tc.retry || strings.Contains(err.Error(), "private source") || strings.Contains(err.Error(), fixtureToken) {
			t.Fatal(updates, err)
		}
	}
	c := receiveClient(t, `{"ok":true,"result":[]}`, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Receive(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("caller cancellation lost", err)
	}
}

func TestTelegramReceivePreservesSourceAndUsesOnlySuppliedOffset(t *testing.T) {
	var calls atomic.Int32
	c := receiveClient(t, `{"ok":true,"result":[`+incomingText+`]}`, func(r *http.Request) {
		calls.Add(1)
		var request struct {
			Offset  int64    `json:"offset"`
			Limit   int      `json:"limit"`
			Timeout int      `json:"timeout"`
			Allowed []string `json:"allowed_updates"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.Offset != 40 || request.Limit != 20 || request.Timeout != 25 || len(request.Allowed) != 1 || request.Allowed[0] != "message" {
			t.Error("unsafe poll parameters", request)
		}
	})
	first, err := c.Receive(t.Context(), 40)
	if err != nil || len(first) != 1 {
		t.Fatal(first, err)
	}
	u := first[0]
	if !u.Valid() || u.Sequence != 41 || u.AccountID != "123456" || u.Channel != "telegram" || u.RejectionCode != "" || u.Envelope == nil {
		t.Fatal(u)
	}
	e := u.Envelope
	if e.Text != "/new 원문 유지" || e.MessageID != "17" || e.ReplyTo != "16" || e.Identity.ExternalActorID != "765" || e.Identity.ConversationID != "-987" || e.Payload != u.Payload || !strings.Contains(u.Payload, `"extra_additive":true`) {
		t.Fatal("source or identity lost", e)
	}
	second, err := c.Receive(t.Context(), 40)
	if err != nil || len(second) != 1 || second[0].Hash() != u.Hash() || calls.Load() != 2 {
		t.Fatal("adapter advanced cursor or changed replay identity", second, err, calls.Load())
	}
	for _, offset := range []int64{-1, math.MaxInt64} {
		if _, err := c.Receive(t.Context(), offset); err == nil {
			t.Fatal("destructive/overflow offset accepted")
		}
	}
	c.verified.Store(false)
	if _, err := c.Receive(t.Context(), 40); err == nil || calls.Load() != 2 {
		t.Fatal("unverified bot polled", err)
	}
}

func TestTelegramReceiveKeepsRejectedUpdatesWithoutInventingActorOrAttachmentHash(t *testing.T) {
	for _, tc := range []struct{ name, update, code string }{
		{"edit", strings.Replace(incomingText, `"message":`, `"edited_message":`, 1), "unsupported_update"},
		{"anonymous", strings.Replace(incomingText, `"text":`, `"sender_chat":{"id":-987},"text":`, 1), "unsupported_identity"},
		{"bot", strings.Replace(incomingText, `"is_bot":false`, `"is_bot":true`, 1), "unsupported_identity"},
		{"missing_identity_kind", strings.Replace(incomingText, `,"is_bot":false`, ``, 1), "unsupported_identity"},
		{"document", strings.Replace(incomingText, `"text":"/new 원문 유지"`, `"caption":"검토","document":{"file_id":"remote-ref","file_unique_id":"not-a-content-hash"}`, 1), "unsupported_content"},
		{"text_with_document", strings.Replace(incomingText, `"text":`, `"document":{"file_id":"remote-ref"},"text":`, 1), "unsupported_content"},
		{"topic", strings.Replace(incomingText, `"text":`, `"message_thread_id":12,"text":`, 1), "unsupported_thread"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := receiveClient(t, `{"ok":true,"result":[`+tc.update+`]}`, nil)
			updates, err := c.Receive(t.Context(), 0)
			if err != nil || len(updates) != 1 || !updates[0].Valid() || updates[0].RejectionCode != tc.code || updates[0].Envelope != nil || updates[0].Payload == "" {
				t.Fatal("rejection dropped source or produced runnable envelope", updates, err)
			}
		})
	}
}

func TestTelegramReceiveRejectsAmbiguousOrIncompleteBatchWithoutPartialProgress(t *testing.T) {
	for _, result := range []string{
		`null`,
		`[` + incomingText + `,` + incomingText + `]`,
		`[` + incomingText + `,` + strings.Replace(incomingText, `"update_id":41`, `"update_id":39`, 1) + `]`,
		`[` + strings.Replace(incomingText, `"update_id":41`, `"update_id":41,"update_id":42`, 1) + `]`,
		`[` + strings.Replace(incomingText, `"update_id":41`, `"update_id":9223372036854775807`, 1) + `]`,
	} {
		c := receiveClient(t, `{"ok":true,"result":`+result+`}`, nil)
		updates, err := c.Receive(t.Context(), 40)
		if err == nil || len(updates) != 0 || strings.Contains(err.Error(), fixtureToken) {
			t.Fatal("ambiguous batch exposed progress or secret", updates, err)
		}
	}
	c := receiveClient(t, `{"ok":true,"result":[]}`, nil)
	updates, err := c.Receive(t.Context(), 40)
	if err != nil || len(updates) != 0 {
		t.Fatal(updates, err)
	}
}
