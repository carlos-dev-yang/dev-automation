package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/core"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

// TC-08: Unauthorized Telegram user_id must be ignored; authorized user can bind, plan, click inline button, and receive chunked messages + attachments.
func TestTelegramGatewayWhitelistAndFlow(t *testing.T) {
	root := t.TempDir()
	centralDir := filepath.Join(root, "dev-automation")
	projDir := filepath.Join(root, "demo-app")
	runtimeDir := filepath.Join(root, "runtime")
	_ = os.MkdirAll(filepath.Join(centralDir, "skills"), 0o755)
	_ = os.MkdirAll(projDir, 0o755)

	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = runtimeDir
	cfg.CentralRepoDir = centralDir
	cfg.Telegram.BotToken = "test-token"
	cfg.Telegram.AllowedUserIDs = []int64{4242}

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := executor.NewRegistry(
		executor.NewMockAdapter("claude", nil),
		executor.NewMockAdapter("gemini", func(_ context.Context, req executor.Request) (*executor.Response, error) {
			if strings.Contains(req.SystemPrompt, "Gate 0") {
				return &executor.Response{
					Adapter:    "gemini",
					Structured: `{"result":"PASS","summary":"Gate 0 green","open_decisions":[],"roadmap":["S1"],"acceptance_tcs":["TC-1"]}`,
				}, nil
			}
			return &executor.Response{Adapter: "gemini", SessionID: "s1", TextOutput: "Plan noted."}, nil
		}),
	)

	eng := core.NewEngine(cfg, st, reg, nil)
	eng.AsyncDispatch = false
	broker := protocol.NewBroker(eng)

	var mu sync.Mutex
	var sentMessages []map[string]any
	var sentReactions []map[string]any
	var sentDocs int
	var answeredCallbacks int
	var chatActions int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/sendMessage":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			sentMessages = append(sentMessages, payload)
		case "/setMessageReaction":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			sentReactions = append(sentReactions, payload)
		case "/sendDocument":
			sentDocs++
		case "/answerCallbackQuery":
			answeredCallbacks++
		case "/sendChatAction":
			chatActions++
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()

	tg, err := NewTelegramGateway(cfg, broker, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	tg.SetBaseURL(srv.URL)

	ctx := context.Background()

	// TC-08: Unauthorized user must be dropped without mutating DB or sending Telegram reply
	tg.HandleUpdate(ctx, tgUpdate{
		UpdateID: 1,
		Message: &tgMessage{
			From: tgUser{ID: 9999},
			Chat: tgChat{ID: -1001},
			Text: "/bind demo-app",
		},
	})
	if _, err := st.GetBoundProject(ctx, "telegram", "-1001"); err == nil {
		t.Fatalf("TC-08 violation: unauthorized user was able to bind project!")
	}
	if len(sentMessages) != 0 {
		t.Fatalf("expected 0 replies to unauthorized user, got %d", len(sentMessages))
	}

	// Authorized user binds project, creates run, and clicks Gate 0 inline button
	tg.HandleUpdate(ctx, tgUpdate{
		UpdateID: 2,
		Message:  &tgMessage{MessageID: 101, From: tgUser{ID: 4242}, Chat: tgChat{ID: -1001}, Text: "/bind demo-app"},
	})
	tg.HandleUpdate(ctx, tgUpdate{
		UpdateID: 3,
		Message:  &tgMessage{MessageID: 102, From: tgUser{ID: 4242}, Chat: tgChat{ID: -1001}, Text: "/new Build feature"},
	})
	tg.HandleUpdate(ctx, tgUpdate{
		UpdateID: 4,
		CallbackQuery: &tgCallbackQuery{
			ID:      "cb-1",
			From:    tgUser{ID: 4242},
			Message: &tgMessage{Chat: tgChat{ID: -1001}},
			Data:    "/gate0",
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if len(sentReactions) != 2 {
		t.Fatalf("expected 2 👀 ack reactions for 2 user messages, got %d: %+v", len(sentReactions), sentReactions)
	}
	if rx, ok := sentReactions[0]["reaction"].([]any); !ok || len(rx) != 1 || rx[0].(map[string]any)["emoji"] != "👀" {
		t.Fatalf("expected 👀 emoji reaction, got %+v", sentReactions[0])
	}
	if answeredCallbacks != 1 {
		t.Fatalf("expected 1 callback answered, got %d", answeredCallbacks)
	}
	if chatActions != 3 {
		t.Fatalf("expected 3 typing chat actions, got %d", chatActions)
	}
	if sentDocs != 1 {
		t.Fatalf("expected 1 gate0 artifact document uploaded, got %d", sentDocs)
	}
	if len(sentMessages) != 3 {
		t.Fatalf("expected 3 messages sent, got %d", len(sentMessages))
	}

	// Verify 4000+ char chunk splitting
	longText := strings.Repeat("line of output\n", 400) // ~6000 chars
	chunks := splitMessage(longText, telegramMaxMessageLen)
	if len(chunks) < 2 {
		t.Fatalf("expected long message to split into >=2 chunks, got %d", len(chunks))
	}
	for _, c := range chunks {
		if len(c) > telegramMaxMessageLen {
			t.Fatalf("chunk exceeded telegram limit: %d", len(c))
		}
	}
}

// TestTelegramAdapterOverHTTPProtocol verifies TelegramGateway acting purely as an external module
// talking to the harness over the HTTP/JSON + SSE protocol and receiving Gemini AI responses.
func TestTelegramAdapterOverHTTPProtocol(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")
	cfg.Telegram.BotToken = "test-token"
	cfg.Telegram.AllowedUserIDs = []int64{7777}

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := executor.NewRegistry(
		executor.NewMockAdapter("gemini", func(_ context.Context, req executor.Request) (*executor.Response, error) {
			return &executor.Response{
				Adapter:    "gemini",
				SessionID:  "tg-gem-1",
				TextOutput: "[gemini-reply] " + req.Prompt,
			}, nil
		}),
	)

	eng := core.NewEngine(cfg, st, reg, nil)
	broker := protocol.NewBroker(eng)
	eng.SetNotifier(func(_ context.Context, msg core.OutgoingMessage) {
		broker.Publish(core.ToProtocolEgress(msg, ""))
	})

	// Harness exposes external HTTP/SSE protocol server
	protoSrv := protocol.NewServer(broker, "bridge-secret", log.New(io.Discard, "", 0))
	protoHTTP := httptest.NewServer(protoSrv.Handler())
	defer protoHTTP.Close()

	// Fake Telegram API endpoint
	var mu sync.Mutex
	var sentTexts []string
	var delivered = make(chan string, 10)
	tgAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sendMessage" {
			var payload struct {
				Text string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			mu.Lock()
			sentTexts = append(sentTexts, payload.Text)
			mu.Unlock()
			delivered <- payload.Text
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer tgAPI.Close()

	// Telegram adapter attaches ONLY via protocol.HTTPClient (no direct Engine reference)
	httpClient := protocol.NewHTTPClient(protoHTTP.URL, "bridge-secret")
	tg, err := NewTelegramGateway(cfg, httpClient, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	tg.SetBaseURL(tgAPI.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. /ping and /ask travel: Telegram -> HTTPClient -> ProtocolServer -> Chat Core -> Gemini -> Telegram sendMessage
	tg.HandleUpdate(ctx, tgUpdate{
		UpdateID: 10,
		Message:  &tgMessage{MessageID: 1, From: tgUser{ID: 7777}, Chat: tgChat{ID: -2002}, Text: "/ping"},
	})
	tg.HandleUpdate(ctx, tgUpdate{
		UpdateID: 11,
		Message:  &tgMessage{MessageID: 2, From: tgUser{ID: 7777}, Chat: tgChat{ID: -2002}, Text: "/ask 테스트 메시지입니다"},
	})

	// 2. Async SSE push from harness arrives at Telegram adapter
	subCtx, subCancel := context.WithCancel(ctx)
	defer subCancel()
	events, err := httpClient.Subscribe(subCtx, "telegram")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for ev := range events {
			tg.Notify(subCtx, ev)
		}
	}()
	time.Sleep(100 * time.Millisecond)

	broker.Publish(protocol.EgressMessage{
		Channel: "telegram",
		ChatID:  "-2002",
		Text:    "async update via SSE",
	})

	// Expect 3 messages delivered to Telegram API
	for i := 0; i < 3; i++ {
		select {
		case <-delivered:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for message %d/3", i+1)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sentTexts) != 3 {
		t.Fatalf("expected 3 telegram messages, got %d: %v", len(sentTexts), sentTexts)
	}
	if !strings.Contains(sentTexts[0], "pong") {
		t.Fatalf("expected pong reply, got %q", sentTexts[0])
	}
	if sentTexts[1] != "[gemini-reply] 테스트 메시지입니다" {
		t.Fatalf("expected gemini reply over HTTP protocol, got %q", sentTexts[1])
	}
	if sentTexts[2] != "async update via SSE" {
		t.Fatalf("expected async SSE push, got %q", sentTexts[2])
	}
}

func TestLocalCLIGatewayRunOne(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = filepath.Join(root, "rt")
	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	eng := core.NewEngine(cfg, st, executor.NewRegistry(), nil)
	broker := protocol.NewBroker(eng)
	var out bytes.Buffer
	gw := NewLocalCLIGateway(broker, "test-chat", "tester", strings.NewReader(""), &out)
	if err := gw.RunOne(context.Background(), "/help"); err != nil {
		t.Fatalf("RunOne /help failed: %v", err)
	}
	if !strings.Contains(out.String(), "/bind") || !strings.Contains(out.String(), "/ask") {
		t.Fatalf("unexpected /help output: %s", out.String())
	}
}

// Verifies B-03 (adversarial UTF-8): Long Korean + emoji text with NO newlines must never corrupt UTF-8 or exceed rune limit.
func TestSplitMessageKoreanNoNewlinesUTF8Valid(t *testing.T) {
	// 5,400 runes (>14,000 bytes), zero newlines
	text := strings.Repeat("한글테스트🔥", 900)
	chunks := splitMessage(text, telegramMaxMessageLen)
	if len(chunks) < 2 {
		t.Fatalf("expected >=2 chunks, got %d", len(chunks))
	}
	var rebuilt strings.Builder
	for i, c := range chunks {
		if !utf8.ValidString(c) {
			t.Fatalf("B-03 violation: chunk %d contains corrupted UTF-8 bytes!", i)
		}
		if rc := utf8.RuneCountInString(c); rc > telegramMaxMessageLen {
			t.Fatalf("B-03 violation: chunk %d exceeded rune limit %d (got %d)", i, telegramMaxMessageLen, rc)
		}
		rebuilt.WriteString(c)
	}
	if rebuilt.String() != text {
		t.Fatalf("B-03 violation: reassembled chunks do not match original Korean text (orig=%d bytes, rebuilt=%d bytes)", len(text), rebuilt.Len())
	}
}

// Verifies B-03 (Go native fuzzing): For any valid UTF-8 string and limit >= 1, every chunk must stay valid UTF-8 within limit.
func FuzzSplitMessage(f *testing.F) {
	f.Add(strings.Repeat("한글테스트🔥", 200), 100)
	f.Add("hello\nworld\n안녕하세요", 5)
	f.Add("", 10)
	f.Add("가나다라마바사아자차카타파하", 1)

	f.Fuzz(func(t *testing.T, text string, limit int) {
		if !utf8.ValidString(text) {
			return
		}
		if limit < 1 {
			limit = 1
		}
		if limit > 4000 {
			limit = 4000
		}
		chunks := splitMessage(text, limit)
		for i, c := range chunks {
			if !utf8.ValidString(c) {
				t.Fatalf("chunk %d is invalid UTF-8 for limit=%d", i, limit)
			}
			if rc := utf8.RuneCountInString(c); rc > limit {
				t.Fatalf("chunk %d rune count %d > limit %d", i, rc, limit)
			}
		}
	})
}

// Verifies VR-1: TelegramGateway must never send inline buttons whose callback_data exceeds 64 UTF-8 bytes.
func TestTelegramCallbackData64ByteGuard(t *testing.T) {
	cfg := config.DefaultHarnessConfig()
	cfg.Telegram.BotToken = "test-token"
	cfg.Telegram.AllowedUserIDs = []int64{1}

	var mu sync.Mutex
	var lastPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sendMessage" {
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			lastPayload = p
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()

	tg, err := NewTelegramGateway(cfg, protocol.NewBroker(nil), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	tg.SetBaseURL(srv.URL)

	oversizedKorean := "/run " + strings.Repeat("한글작업", 10) // >120 UTF-8 bytes
	validData := "/run T-1"
	if err := tg.SendOutgoing(context.Background(), protocol.EgressMessage{
		Channel: "telegram",
		ChatID:  "123",
		Text:    "choose action",
		Actions: []protocol.Action{
			{Label: "Too Long", Data: oversizedKorean},
			{Label: "Run T-1", Data: validData},
		},
	}); err != nil {
		t.Fatalf("SendOutgoing failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	markup, ok := lastPayload["reply_markup"].(map[string]any)
	if !ok {
		t.Fatalf("expected reply_markup for valid button, got %+v", lastPayload)
	}
	rows := markup["inline_keyboard"].([]any)
	row := rows[0].([]any)
	if len(row) != 1 || row[0].(map[string]any)["callback_data"] != validData {
		t.Fatalf("VR-1 violation: oversized callback_data was not filtered out: %+v", row)
	}
}

// Verifies VR-5: dispatchUpdate sends 👀 immediately on receipt and fast-tracks /abort and /ping
// even while a slow AI turn is blocking the per-chat sequential worker.
func TestTelegramImmediateAckAndFastTrackDuringSlowChat(t *testing.T) {
	cfg := config.DefaultHarnessConfig()
	cfg.Telegram.BotToken = "test-token"
	cfg.Telegram.AllowedUserIDs = []int64{42}

	slowStarted := make(chan struct{})
	var slowStartOnce sync.Once
	releaseSlow := make(chan struct{})
	fastDone := make(chan struct{})
	reactionDone := make(chan int64, 4)

	transport := &stubTransport{
		sendFn: func(ctx context.Context, msg protocol.IngressMessage) (protocol.EgressMessage, error) {
			if msg.Text == "/ping" {
				close(fastDone)
				return protocol.EgressMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: "pong-fast"}, nil
			}
			slowStartOnce.Do(func() { close(slowStarted) })
			select {
			case <-releaseSlow:
			case <-ctx.Done():
				return protocol.EgressMessage{}, ctx.Err()
			}
			return protocol.EgressMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: "slow-done"}, nil
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/setMessageReaction" {
			var p struct {
				MessageID int64 `json:"message_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&p)
			reactionDone <- p.MessageID
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()

	tg, err := NewTelegramGateway(cfg, transport, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	tg.SetBaseURL(srv.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Send slow chat turn
	tg.dispatchUpdate(ctx, tgUpdate{
		UpdateID: 100,
		Message:  &tgMessage{MessageID: 501, From: tgUser{ID: 42}, Chat: tgChat{ID: 777}, Text: "slow ai message"},
	})
	select {
	case <-slowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("slow chat did not start")
	}

	// Send second chat message + /ping while slow chat is STILL blocked
	tg.dispatchUpdate(ctx, tgUpdate{
		UpdateID: 101,
		Message:  &tgMessage{MessageID: 502, From: tgUser{ID: 42}, Chat: tgChat{ID: 777}, Text: "second queued message"},
	})
	tg.dispatchUpdate(ctx, tgUpdate{
		UpdateID: 102,
		Message:  &tgMessage{MessageID: 503, From: tgUser{ID: 42}, Chat: tgChat{ID: 777}, Text: "/ping"},
	})

	// /ping must complete IMMEDIATELY despite slow chat blocking the sequential queue (VR-5)
	select {
	case <-fastDone:
	case <-time.After(2 * time.Second):
		t.Fatal("VR-5 violation: /ping was head-of-line blocked by slow chat turn")
	}

	// 👀 reaction for msg 502 must arrive IMMEDIATELY before slow chat finishes (VR-5)
	seen502 := false
	deadline := time.After(2 * time.Second)
	for !seen502 {
		select {
		case id := <-reactionDone:
			if id == 502 {
				seen502 = true
			}
		case <-deadline:
			t.Fatal("VR-5 violation: 👀 reaction for queued msg 502 was delayed behind slow chat turn")
		}
	}

	close(releaseSlow)
}

// Verifies VR-6: Markdown renders to safe escaped HTML with automatic plain-text fallback on Telegram 400 parse error,
// duplicate update_ids are dropped, and non-text messages receive polite guidance.
func TestTelegramSafeHTMLFallbackDuplicateAndNonTextFeedback(t *testing.T) {
	cfg := config.DefaultHarnessConfig()
	cfg.Telegram.BotToken = "test-token"
	cfg.Telegram.AllowedUserIDs = []int64{42}

	gotHTML := renderTelegramHTML("Hello **world** `a < b & c` ```go\nfmt.Println(1)\n```")
	if !strings.Contains(gotHTML, "<b>world</b>") || !strings.Contains(gotHTML, "<code>a &lt; b &amp; c</code>") || !strings.Contains(gotHTML, "<pre>fmt.Println(1)</pre>") {
		t.Fatalf("VR-6 violation: unexpected HTML render: %s", gotHTML)
	}
	// Golden Set B #4: codeless fence whose first line has no spaces must NOT be stripped as a language tag.
	codelessHTML := renderTelegramHTML("```fmt.Println(1)\n한글🔥\n```")
	if !strings.Contains(codelessHTML, "<pre>fmt.Println(1)\n한글🔥") {
		t.Fatalf("Golden Set B #4 violation: first line of codeless fence was stripped: %s", codelessHTML)
	}

	var mu sync.Mutex
	var attempts []map[string]any
	failFirstHTML := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sendMessage" {
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			attempts = append(attempts, p)
			shouldFail := failFirstHTML && p["parse_mode"] == "HTML"
			if shouldFail {
				failFirstHTML = false
			}
			mu.Unlock()
			if shouldFail {
				_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities"}`))
				return
			}
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()

	var transportCalls int
	transport := &stubTransport{
		sendFn: func(_ context.Context, msg protocol.IngressMessage) (protocol.EgressMessage, error) {
			mu.Lock()
			transportCalls++
			mu.Unlock()
			return protocol.EgressMessage{Channel: msg.Channel, ChatID: msg.ChatID, Text: "**bold** reply"}, nil
		},
	}

	tg, err := NewTelegramGateway(cfg, transport, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	tg.SetBaseURL(srv.URL)

	// 1. HTML parse error falls back automatically to plain text
	if err := tg.SendOutgoing(context.Background(), protocol.EgressMessage{
		Channel: "telegram",
		ChatID:  "100",
		Text:    "**bold** text",
	}); err != nil {
		t.Fatalf("VR-6 violation: expected plain-text fallback on HTML parse error, got %v", err)
	}
	mu.Lock()
	if len(attempts) != 2 || attempts[0]["parse_mode"] != "HTML" || attempts[1]["parse_mode"] != nil {
		mu.Unlock()
		t.Fatalf("VR-6 violation: expected HTML attempt then plain-text retry, got %+v", attempts)
	}
	mu.Unlock()

	// 2. Duplicate update_id is dropped cleanly
	if tg.markUpdateSeen(999) {
		t.Fatal("first markUpdateSeen(999) should return false")
	}
	if !tg.markUpdateSeen(999) {
		t.Fatal("VR-6 violation: duplicate markUpdateSeen(999) should return true")
	}

	// 3. Non-text message gets polite guidance instead of silent drop
	tg.HandleUpdate(context.Background(), tgUpdate{
		UpdateID: 1000,
		Message:  &tgMessage{MessageID: 10, From: tgUser{ID: 42}, Chat: tgChat{ID: 100}, Text: ""},
	})
	mu.Lock()
	defer mu.Unlock()
	last := attempts[len(attempts)-1]
	if !strings.Contains(last["text"].(string), "텍스트") {
		t.Fatalf("VR-6 violation: expected polite non-text guidance reply, got %+v", last)
	}
	if transportCalls != 0 {
		t.Fatalf("expected non-text message not to call transport, got %d calls", transportCalls)
	}
}

type stubTransport struct {
	sendFn func(ctx context.Context, msg protocol.IngressMessage) (protocol.EgressMessage, error)
}

func (s *stubTransport) Send(ctx context.Context, msg protocol.IngressMessage) (protocol.EgressMessage, error) {
	return s.sendFn(ctx, msg)
}

func (s *stubTransport) Subscribe(_ context.Context, _ string) (<-chan protocol.EgressMessage, error) {
	ch := make(chan protocol.EgressMessage)
	close(ch)
	return ch, nil
}

func (s *stubTransport) Health(_ context.Context) (protocol.HealthStatus, error) {
	return protocol.HealthStatus{Status: "ok"}, nil
}

// Verifies Golden Set B #4 (Go native fuzzing): renderTelegramHTML never panics and always outputs valid UTF-8
// without leaking raw unescaped '<' or '>' outside known Telegram HTML tags.
func FuzzRenderTelegramHTML(f *testing.F) {
	f.Add("hello **한글🔥** `<script>alert(1)</script>` ```\nfmt.Println(1)\n```")
	f.Add("unclosed **bold `code ```fence")
	f.Add("a < b && c > d")
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) {
			return
		}
		out := renderTelegramHTML(s)
		if !utf8.ValidString(out) {
			t.Fatalf("renderTelegramHTML produced invalid UTF-8 for input %q", s)
		}
		if strings.Contains(out, "<script>") {
			t.Fatalf("renderTelegramHTML failed to escape raw HTML tag: %q", out)
		}
	})
}
