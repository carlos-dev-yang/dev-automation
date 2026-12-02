package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

const (
	telegramMaxMessageLen        = 4000
	telegramMaxCallbackDataBytes = 64
	maxSeenTelegramUpdates       = 512
)

// TelegramGateway is an external channel adapter that bridges Telegram Long-Polling
// to the harness exclusively through the channel-agnostic protocol.Transport.
type TelegramGateway struct {
	cfg       *config.HarnessConfig
	transport protocol.Transport
	client    *http.Client
	baseURL   string
	logger    *log.Logger
	offset    int64

	workersMu sync.Mutex
	workers   map[int64]chan tgUpdate

	seenMu      sync.Mutex
	seenUpdates map[int64]struct{}
	seenOrder   []int64
}

func NewTelegramGateway(cfg *config.HarnessConfig, transport protocol.Transport, logger *log.Logger) (*TelegramGateway, error) {
	if strings.TrimSpace(cfg.Telegram.BotToken) == "" {
		return nil, errors.New("telegram bot_token is empty (set in ~/.dev-automation/adapters/telegram.env or TELEGRAM_BOT_TOKEN)")
	}
	if transport == nil {
		return nil, errors.New("telegram gateway requires a protocol.Transport")
	}
	if logger == nil {
		logger = log.Default()
	}
	pollSec := cfg.Telegram.PollTimeoutSeconds
	if pollSec <= 0 {
		pollSec = 30
	}
	return &TelegramGateway{
		cfg:       cfg,
		transport: transport,
		baseURL:   "https://api.telegram.org/bot" + cfg.Telegram.BotToken,
		client: &http.Client{
			Timeout: time.Duration(pollSec+15) * time.Second,
		},
		logger:      logger,
		workers:     make(map[int64]chan tgUpdate),
		seenUpdates: make(map[int64]struct{}, maxSeenTelegramUpdates),
	}, nil
}

// SetBaseURL overrides the Telegram API base URL (used in httptest unit tests).
func (g *TelegramGateway) SetBaseURL(url string) {
	g.baseURL = strings.TrimRight(url, "/")
}

// VerifyBot checks token validity via Telegram getMe API before entering the polling loop.
func (g *TelegramGateway) VerifyBot(ctx context.Context) (string, error) {
	resp, _, err := g.callJSON(ctx, "getMe", map[string]any{})
	if err != nil {
		return "", err
	}
	var me struct {
		ID        int64  `json:"id"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
	}
	if err := json.Unmarshal(resp.Result, &me); err != nil {
		return "", fmt.Errorf("decode getMe: %w", err)
	}
	return fmt.Sprintf("@%s (id=%d)", me.Username, me.ID), nil
}

// Notify delivers an async protocol.EgressMessage to Telegram.
func (g *TelegramGateway) Notify(ctx context.Context, msg protocol.EgressMessage) {
	if msg.Channel != "telegram" || msg.ChatID == "" {
		return
	}
	if err := g.SendOutgoing(ctx, msg); err != nil {
		g.logger.Printf("[telegram] notify error (chat=%s): %v", msg.ChatID, err)
	}
}

// Run subscribes to async protocol events and runs the Telegram Long-Polling loop until ctx is cancelled.
func (g *TelegramGateway) Run(ctx context.Context) error {
	if botIdentity, err := g.VerifyBot(ctx); err != nil {
		g.logger.Printf("[telegram] warning: getMe check failed: %v", err)
	} else {
		g.logger.Printf("[telegram] authenticated as %s", botIdentity)
	}

	events, err := g.transport.Subscribe(ctx, "telegram")
	if err != nil {
		return fmt.Errorf("telegram subscribe protocol events: %w", err)
	}
	go func() {
		for ev := range events {
			g.Notify(ctx, ev)
		}
	}()

	g.logger.Printf("[telegram] long-polling started (allowed_users=%d, poll_timeout=%ds)", len(g.cfg.Telegram.AllowedUserIDs), g.cfg.Telegram.PollTimeoutSeconds)
	backoff := time.Second
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		updates, retryAfter, err := g.getUpdates(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			wait := backoff
			if retryAfter > 0 {
				wait = retryAfter
			} else {
				backoff = min(backoff*2, 30*time.Second)
			}
			g.logger.Printf("[telegram] getUpdates error: %v (retrying in %s)", err, wait)
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		backoff = time.Second

		for _, u := range updates {
			if u.UpdateID >= g.offset {
				g.offset = u.UpdateID + 1
			}
			g.dispatchUpdate(ctx, u)
		}
	}
}

// dispatchUpdate deduplicates update_id, acknowledges receipt immediately with 👀 before queueing,
// fast-tracks control commands (/abort, /status, /tasks, etc.) so they never block behind slow AI turns,
// and queues normal chat updates per chat_id (VR-5, VR-6).
func (g *TelegramGateway) dispatchUpdate(ctx context.Context, u tgUpdate) {
	if g.markUpdateSeen(u.UpdateID) {
		return
	}
	chatID := extractChatID(u)
	if chatID == 0 {
		return
	}
	senderID := extractSenderID(u)
	if !g.cfg.IsUserAllowed(senderID) {
		g.logger.Printf("[telegram] SECURITY: ignored message from unauthorized user_id=%d chat_id=%d", senderID, chatID)
		return
	}

	text := extractUpdateText(u)
	if u.Message != nil && u.Message.MessageID > 0 && text != "" {
		u.ackSent = true
		chatIDStr := strconv.FormatInt(chatID, 10)
		msgID := u.Message.MessageID
		go func() {
			ackCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			if err := g.setMessageReaction(ackCtx, chatIDStr, msgID, "👀"); err != nil {
				g.logger.Printf("[telegram] reaction warning (chat=%d msg=%d): %v", chatID, msgID, err)
			}
		}()
	}

	if isFastTrackControlCommand(text) {
		go g.HandleUpdate(ctx, u)
		return
	}

	g.workersMu.Lock()
	ch, ok := g.workers[chatID]
	if !ok {
		ch = make(chan tgUpdate, 32)
		g.workers[chatID] = ch
		go func(id int64, queue chan tgUpdate) {
			defer func() {
				g.workersMu.Lock()
				if g.workers[id] == queue {
					delete(g.workers, id)
				}
				g.workersMu.Unlock()
			}()
			for {
				select {
				case <-ctx.Done():
					return
				case upd := <-queue:
					g.HandleUpdate(ctx, upd)
				}
			}
		}(chatID, ch)
	}
	g.workersMu.Unlock()

	select {
	case ch <- u:
	default:
		g.logger.Printf("[telegram] chat=%d worker queue full; dropping update_id=%d", chatID, u.UpdateID)
	}
}

func (g *TelegramGateway) markUpdateSeen(updateID int64) bool {
	if updateID <= 0 {
		return false
	}
	g.seenMu.Lock()
	defer g.seenMu.Unlock()
	if g.seenUpdates == nil {
		g.seenUpdates = make(map[int64]struct{}, maxSeenTelegramUpdates)
	}
	if _, dup := g.seenUpdates[updateID]; dup {
		return true
	}
	g.seenUpdates[updateID] = struct{}{}
	g.seenOrder = append(g.seenOrder, updateID)
	if len(g.seenOrder) > maxSeenTelegramUpdates {
		evict := g.seenOrder[0]
		g.seenOrder = g.seenOrder[1:]
		delete(g.seenUpdates, evict)
	}
	return false
}

func extractSenderID(u tgUpdate) int64 {
	if u.CallbackQuery != nil {
		return u.CallbackQuery.From.ID
	}
	if u.Message != nil {
		return u.Message.From.ID
	}
	return 0
}

func extractUpdateText(u tgUpdate) string {
	if u.CallbackQuery != nil {
		return strings.TrimSpace(u.CallbackQuery.Data)
	}
	if u.Message != nil {
		if t := strings.TrimSpace(u.Message.Text); t != "" {
			return t
		}
		return strings.TrimSpace(u.Message.Caption)
	}
	return ""
}

func isFastTrackControlCommand(text string) bool {
	if !strings.HasPrefix(text, "/") {
		return false
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	cmd := strings.ToLower(strings.Split(fields[0], "@")[0])
	switch cmd {
	case "/ping", "/status", "/tasks", "/nodes", "/cli-errors", "/abort", "/cancel", "/help", "/start":
		return true
	default:
		return false
	}
}

func extractChatID(u tgUpdate) int64 {
	if u.CallbackQuery != nil && u.CallbackQuery.Message != nil {
		return u.CallbackQuery.Message.Chat.ID
	}
	if u.Message != nil {
		return u.Message.Chat.ID
	}
	return 0
}

type tgUpdate struct {
	UpdateID      int64            `json:"update_id"`
	Message       *tgMessage       `json:"message"`
	CallbackQuery *tgCallbackQuery `json:"callback_query"`
	ackSent       bool
}

type tgUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type tgChat struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

type tgMessage struct {
	MessageID int64  `json:"message_id"`
	From      tgUser `json:"from"`
	Chat      tgChat `json:"chat"`
	Text      string `json:"text"`
	Caption   string `json:"caption"`
}

type tgCallbackQuery struct {
	ID      string     `json:"id"`
	From    tgUser     `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}

type tgAPIResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Parameters  *struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// HandleUpdate enforces the user_id whitelist (TC-08) and forwards normalized messages over protocol.Transport.
func (g *TelegramGateway) HandleUpdate(ctx context.Context, u tgUpdate) {
	var senderID int64
	var username string
	var chatID int64
	var chatTitle string
	var text string
	var callbackID string
	var msgID string
	var tgMsgID int64

	if u.CallbackQuery != nil && u.CallbackQuery.Message != nil {
		senderID = u.CallbackQuery.From.ID
		username = u.CallbackQuery.From.Username
		chatID = u.CallbackQuery.Message.Chat.ID
		chatTitle = u.CallbackQuery.Message.Chat.Title
		text = strings.TrimSpace(u.CallbackQuery.Data)
		callbackID = u.CallbackQuery.ID
		msgID = "tg-cb-" + callbackID
	} else if u.Message != nil {
		senderID = u.Message.From.ID
		username = u.Message.From.Username
		chatID = u.Message.Chat.ID
		chatTitle = u.Message.Chat.Title
		text = strings.TrimSpace(u.Message.Text)
		if text == "" {
			text = strings.TrimSpace(u.Message.Caption)
		}
		tgMsgID = u.Message.MessageID
		msgID = fmt.Sprintf("tg-%d-%d", chatID, u.Message.MessageID)
	} else {
		return
	}

	if !g.cfg.IsUserAllowed(senderID) {
		g.logger.Printf("[telegram] SECURITY: ignored message from unauthorized user_id=%d chat_id=%d", senderID, chatID)
		return
	}

	if callbackID != "" {
		_ = g.answerCallbackQuery(ctx, callbackID)
	}
	chatIDStr := strconv.FormatInt(chatID, 10)
	if text == "" {
		if u.Message != nil {
			_ = g.SendOutgoing(ctx, protocol.EgressMessage{
				ProtocolVersion: protocol.Version,
				Channel:         "telegram",
				ChatID:          chatIDStr,
				Text:            "현재는 텍스트 메시지와 슬래시 명령어만 지원합니다. 텍스트로 요청해 주세요. (/help)",
			})
		}
		return
	}

	// Immediately acknowledge receipt with 👀 reaction on incoming user messages if not already sent by dispatchUpdate (best-effort).
	if tgMsgID > 0 && !u.ackSent {
		if err := g.setMessageReaction(ctx, chatIDStr, tgMsgID, "👀"); err != nil {
			g.logger.Printf("[telegram] reaction warning (chat=%d msg=%d): %v", chatID, tgMsgID, err)
		}
	}

	// Keep "typing" indicator alive while waiting on multi-tier AI responses (>5s).
	// Skip typing loop for instant fast-track control commands so /abort or /ping never waits on Telegram API (Golden Set B #4).
	if !isFastTrackControlCommand(text) {
		stopTyping := g.startTypingLoop(ctx, chatIDStr)
		defer stopTyping()
	}

	meta := map[string]string{
		"telegram_update_id": strconv.FormatInt(u.UpdateID, 10),
	}
	if username != "" {
		meta["telegram_username"] = username
	}
	if chatTitle != "" {
		meta["telegram_chat_title"] = chatTitle
	}

	reply, err := g.transport.Send(ctx, protocol.IngressMessage{
		MessageID: msgID,
		Channel:   "telegram",
		ChatID:    chatIDStr,
		UserID:    fmt.Sprintf("tg:%d", senderID),
		Text:      text,
		Metadata:  meta,
		SentAt:    time.Now().UTC(),
	})
	if err != nil {
		_ = g.SendOutgoing(ctx, protocol.EgressMessage{
			ProtocolVersion: protocol.Version,
			Channel:         "telegram",
			ChatID:          chatIDStr,
			Text:            fmt.Sprintf("Error: %v", err),
		})
		return
	}
	if err := g.SendOutgoing(ctx, reply); err != nil {
		g.logger.Printf("[telegram] send reply error (chat=%d): %v", chatID, err)
	}
}

func (g *TelegramGateway) getUpdates(ctx context.Context) ([]tgUpdate, time.Duration, error) {
	payload := map[string]any{
		"offset":          g.offset,
		"timeout":         g.cfg.Telegram.PollTimeoutSeconds,
		"allowed_updates": []string{"message", "callback_query"},
	}
	resp, retryAfter, err := g.callJSON(ctx, "getUpdates", payload)
	if err != nil {
		return nil, retryAfter, err
	}
	var updates []tgUpdate
	if err := json.Unmarshal(resp.Result, &updates); err != nil {
		return nil, 0, fmt.Errorf("decode getUpdates: %w", err)
	}
	return updates, 0, nil
}

// SendOutgoing splits messages >4000 chars, renders basic Markdown to Telegram-safe HTML (with plain-text fallback),
// attaches inline action buttons (enforcing Telegram's 64-byte callback_data limit) to the last chunk, and uploads optional artifact files.
func (g *TelegramGateway) SendOutgoing(ctx context.Context, msg protocol.EgressMessage) error {
	chunks := splitMessage(msg.Text, telegramMaxMessageLen)
	for i, chunk := range chunks {
		htmlText := renderTelegramHTML(chunk)
		payload := map[string]any{
			"chat_id":    msg.ChatID,
			"text":       htmlText,
			"parse_mode": "HTML",
		}
		var replyMarkup map[string]any
		if i == len(chunks)-1 && len(msg.Actions) > 0 {
			var row []map[string]string
			for _, a := range msg.Actions {
				if len(a.Data) == 0 || len(a.Data) > telegramMaxCallbackDataBytes {
					g.logger.Printf("[telegram] skipping inline action %q: callback_data length %d exceeds %d bytes", a.Label, len(a.Data), telegramMaxCallbackDataBytes)
					continue
				}
				row = append(row, map[string]string{
					"text":          a.Label,
					"callback_data": a.Data,
				})
			}
			if len(row) > 0 {
				replyMarkup = map[string]any{
					"inline_keyboard": [][]map[string]string{row},
				}
				payload["reply_markup"] = replyMarkup
			}
		}
		if _, _, err := g.callJSON(ctx, "sendMessage", payload); err != nil {
			if isTelegramParseError(err) {
				fallback := map[string]any{
					"chat_id": msg.ChatID,
					"text":    chunk,
				}
				if replyMarkup != nil {
					fallback["reply_markup"] = replyMarkup
				}
				if _, _, fbErr := g.callJSON(ctx, "sendMessage", fallback); fbErr != nil {
					return fbErr
				}
				continue
			}
			return err
		}
	}

	if msg.Attachment != "" {
		if st, err := os.Stat(msg.Attachment); err == nil && !st.IsDir() && st.Size() > 0 {
			if err := g.sendDocument(ctx, msg.ChatID, msg.Attachment); err != nil {
				return err
			}
		}
	}
	return nil
}

func isTelegramParseError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "parse") || strings.Contains(lower, "entities")
}

// renderTelegramHTML escapes HTML metacharacters first, then converts fenced code blocks (```),
// inline code (`...`), and bold (**...**) into Telegram-safe HTML tags (VR-6).
func renderTelegramHTML(input string) string {
	escaped := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(input)
	var out strings.Builder
	out.Grow(len(escaped) + 32)

	i := 0
	for i < len(escaped) {
		// Fenced code block ```...```
		if strings.HasPrefix(escaped[i:], "```") {
			rest := escaped[i+3:]
			if end := strings.Index(rest, "```"); end >= 0 {
				code := rest[:end]
				// Strip optional language tag only when the opening line is a valid language identifier (Golden Set B #4).
				if nl := strings.IndexByte(code, '\n'); nl >= 0 && isValidFenceLang(strings.TrimSpace(code[:nl])) {
					code = code[nl+1:]
				}
				out.WriteString("<pre>")
				out.WriteString(strings.TrimRight(code, "\n"))
				out.WriteString("</pre>")
				i += 3 + end + 3
				continue
			}
		}
		// Inline code `...` (single line)
		if escaped[i] == '`' {
			rest := escaped[i+1:]
			if end := strings.IndexByte(rest, '`'); end > 0 && !strings.ContainsRune(rest[:end], '\n') {
				out.WriteString("<code>")
				out.WriteString(rest[:end])
				out.WriteString("</code>")
				i += 1 + end + 1
				continue
			}
		}
		// Bold **...** (single line)
		if strings.HasPrefix(escaped[i:], "**") {
			rest := escaped[i+2:]
			if end := strings.Index(rest, "**"); end > 0 && !strings.ContainsRune(rest[:end], '\n') {
				out.WriteString("<b>")
				out.WriteString(rest[:end])
				out.WriteString("</b>")
				i += 2 + end + 2
				continue
			}
		}
		out.WriteByte(escaped[i])
		i++
	}
	return out.String()
}

func isValidFenceLang(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '+' || r == '#' {
			continue
		}
		return false
	}
	return true
}

func (g *TelegramGateway) setMessageReaction(ctx context.Context, chatID string, messageID int64, emoji string) error {
	_, _, err := g.callJSON(ctx, "setMessageReaction", map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"reaction": []map[string]string{
			{
				"type":  "emoji",
				"emoji": emoji,
			},
		},
	})
	return err
}

func (g *TelegramGateway) startTypingLoop(parent context.Context, chatID string) func() {
	typingCtx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		sendOnce := func() {
			reqCtx, reqCancel := context.WithTimeout(typingCtx, 4*time.Second)
			defer reqCancel()
			_ = g.sendChatAction(reqCtx, chatID, "typing")
		}
		sendOnce()
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-typingCtx.Done():
				return
			case <-ticker.C:
				sendOnce()
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (g *TelegramGateway) sendChatAction(ctx context.Context, chatID, action string) error {
	_, _, err := g.callJSON(ctx, "sendChatAction", map[string]any{
		"chat_id": chatID,
		"action":  action,
	})
	return err
}

func (g *TelegramGateway) answerCallbackQuery(ctx context.Context, callbackID string) error {
	_, _, err := g.callJSON(ctx, "answerCallbackQuery", map[string]any{
		"callback_query_id": callbackID,
	})
	return err
}

func (g *TelegramGateway) callJSON(ctx context.Context, method string, payload any) (*tgAPIResponse, time.Duration, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := g.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, 0, err
	}
	var apiResp tgAPIResponse
	if err := json.Unmarshal(raw, &apiResp); err != nil {
		return nil, 0, fmt.Errorf("telegram %s status=%d invalid json: %w", method, res.StatusCode, err)
	}
	if !apiResp.OK {
		var retryAfter time.Duration
		if apiResp.Parameters != nil && apiResp.Parameters.RetryAfter > 0 {
			retryAfter = time.Duration(apiResp.Parameters.RetryAfter) * time.Second
		}
		return &apiResp, retryAfter, fmt.Errorf("telegram %s error %d: %s", method, apiResp.ErrorCode, apiResp.Description)
	}
	return &apiResp, 0, nil
}

func (g *TelegramGateway) sendDocument(ctx context.Context, chatID, filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("chat_id", chatID); err != nil {
		return err
	}
	part, err := mw.CreateFormFile("document", filepath.Base(filePath))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, f); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/sendDocument", &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	res, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	var apiResp tgAPIResponse
	if err := json.Unmarshal(raw, &apiResp); err != nil || !apiResp.OK {
		return fmt.Errorf("telegram sendDocument failed: status=%d body=%s", res.StatusCode, string(raw))
	}
	return nil
}

func splitMessage(text string, limit int) []string {
	if limit <= 0 {
		limit = telegramMaxMessageLen
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return []string{text}
	}
	var chunks []string
	for len(runes) > limit {
		cut := -1
		for i := limit - 1; i > 0; i-- {
			if runes[i] == '\n' {
				cut = i
				break
			}
		}
		if cut > 0 {
			chunk := strings.TrimRight(string(runes[:cut]), " \t\r")
			if chunk != "" {
				chunks = append(chunks, chunk)
			}
			// Skip the newline separator itself
			runes = runes[cut+1:]
		} else {
			chunks = append(chunks, string(runes[:limit]))
			runes = runes[limit:]
		}
	}
	if len(runes) > 0 {
		chunks = append(chunks, string(runes))
	}
	return chunks
}
