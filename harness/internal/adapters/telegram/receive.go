package telegram

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Receive uses only the supplied durable offset. It neither advances a cursor
// nor admits work. A higher offset acknowledges earlier updates at the provider.
func (c *Client) Receive(ctx context.Context, offset int64) ([]domain.ChannelUpdate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if offset < 0 || offset == math.MaxInt64 {
		return nil, domain.ErrInvalidRequest
	}
	if !c.verified.Load() {
		return nil, domain.ErrUnauthorized
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	body, err := json.Marshal(struct {
		Offset  int64    `json:"offset"`
		Limit   int      `json:"limit"`
		Timeout int      `json:"timeout"`
		Allowed []string `json:"allowed_updates"`
	}{offset, 20, 25, []string{"message"}})
	if err != nil {
		return nil, err
	}
	result := c.call(ctx, "getUpdates", body)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if result.failure != "" || result.status != http.StatusOK || result.envelope.OK == nil || !*result.envelope.OK {
		return nil, receiveFailure(result)
	}
	var raw []json.RawMessage
	if domain.DecodeStrict(result.envelope.Result, &raw) != nil || raw == nil || len(raw) > 20 {
		return nil, domain.ErrInvalidRequest
	}
	updates := make([]domain.ChannelUpdate, 0, len(raw))
	previous := int64(-1)
	for _, item := range raw {
		update, err := c.decodeUpdate(item)
		if err != nil || !update.Valid() || update.Sequence < offset || update.Sequence <= previous {
			return nil, domain.ErrInvalidRequest
		}
		updates = append(updates, update)
		previous = update.Sequence
	}
	return updates, nil
}

func receiveFailure(result httpResult) error {
	if result.failure != "" {
		return &domain.ChannelPollFailure{Code: result.failure}
	}
	failure := &domain.ChannelPollFailure{Code: "provider_unavailable"}
	if result.envelope.ErrorCode != result.status {
		return failure
	}
	switch result.status {
	case http.StatusTooManyRequests:
		failure.Code, failure.RetryAfterSeconds = "rate_limited", result.envelope.Parameters.RetryAfter
	case http.StatusUnauthorized, http.StatusForbidden:
		failure.Code = "authentication_failed"
	case http.StatusConflict:
		failure.Code = "poll_conflict"
	case http.StatusBadRequest:
		failure.Code = "invalid_request"
	}
	return failure
}

type incomingMessage struct {
	ID   int64 `json:"message_id"`
	Date int64 `json:"date"`
	From *struct {
		ID    int64 `json:"id"`
		IsBot *bool `json:"is_bot"`
	} `json:"from"`
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	Text               string          `json:"text"`
	SenderChat         json.RawMessage `json:"sender_chat"`
	BusinessBot        json.RawMessage `json:"sender_business_bot"`
	BusinessConnection string          `json:"business_connection_id"`
	ThreadID           int64           `json:"message_thread_id"`
	IsTopic            bool            `json:"is_topic_message"`
	Reply              *struct {
		ID int64 `json:"message_id"`
	} `json:"reply_to_message"`
}

func (c *Client) decodeUpdate(raw []byte) (domain.ChannelUpdate, error) {
	var normalized any
	if err := domain.DecodeStrict(raw, &normalized); err != nil {
		return domain.ChannelUpdate{}, domain.ErrInvalidRequest
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return domain.ChannelUpdate{}, domain.ErrInvalidRequest
	}
	var fields map[string]json.RawMessage
	if decodeProvider(payload, &fields) != nil {
		return domain.ChannelUpdate{}, domain.ErrInvalidRequest
	}
	u := domain.ChannelUpdate{Channel: "telegram", AccountID: c.accountID, Payload: string(payload), ReceivedAt: time.Now().UnixMilli()}
	if decodeProvider(fields["update_id"], &u.Sequence) != nil || u.Sequence <= 0 || u.Sequence == math.MaxInt64 {
		return domain.ChannelUpdate{}, domain.ErrInvalidRequest
	}
	message, ok := fields["message"]
	if !ok || len(fields) != 2 {
		u.RejectionCode = "unsupported_update"
		return u, nil
	}
	u.Envelope, u.RejectionCode = decodeIncomingMessage(message, u)
	return u, nil
}

func decodeIncomingMessage(raw []byte, u domain.ChannelUpdate) (*domain.InboundEnvelope, string) {
	var m incomingMessage
	if decodeProvider(raw, &m) != nil {
		return nil, "invalid_message"
	}
	if m.From == nil || m.From.ID <= 0 || m.From.IsBot == nil || *m.From.IsBot || len(m.SenderChat) != 0 || len(m.BusinessBot) != 0 || m.BusinessConnection != "" {
		return nil, "unsupported_identity"
	}
	if m.ThreadID != 0 || m.IsTopic {
		return nil, "unsupported_thread"
	}
	if m.ID <= 0 || m.Date <= 0 || !validIncomingChat(m.Chat.ID, m.Chat.Type) || m.Reply != nil && m.Reply.ID <= 0 {
		return nil, "invalid_message"
	}
	if m.Text == "" || containsUnsupportedContent(raw) {
		return nil, "unsupported_content"
	}
	e := &domain.InboundEnvelope{Identity: domain.ChannelIdentity{Channel: "telegram", AccountID: u.AccountID, ConversationID: strconv.FormatInt(m.Chat.ID, 10), ExternalActorID: strconv.FormatInt(m.From.ID, 10)}, MessageID: strconv.FormatInt(m.ID, 10), Text: m.Text, Payload: u.Payload, ReceivedAt: u.ReceivedAt}
	if m.Reply != nil {
		e.ReplyTo = strconv.FormatInt(m.Reply.ID, 10)
	}
	if !e.Valid() {
		return nil, "invalid_message"
	}
	return e, ""
}

func containsUnsupportedContent(raw []byte) bool {
	var fields map[string]json.RawMessage
	if decodeProvider(raw, &fields) != nil {
		return true
	}
	for _, key := range []string{"animation", "audio", "document", "photo", "sticker", "video", "video_note", "voice", "live_photo", "paid_media", "contact", "location", "venue", "poll", "dice", "game", "story", "rich_message", "widget"} {
		if content, ok := fields[key]; ok && string(content) != "null" {
			return true
		}
	}
	return false
}

func validIncomingChat(id int64, kind string) bool {
	return id > 0 && kind == "private" || id < 0 && (kind == "group" || kind == "supergroup")
}
