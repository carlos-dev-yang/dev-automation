// Package telegram owns Telegram HTTP translation, never Run admission or retry authority.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type Client struct {
	endpoint, accountID, token string
	http                       *http.Client
	verified                   atomic.Bool
}

func New(accountID, token string) (*Client, error) {
	prefix, secret, ok := strings.Cut(token, ":")
	if !ok || prefix != accountID || !telegramID(accountID, false) || len(secret) < 16 || len(secret) > 4096 || strings.IndexFunc(secret, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-'
	}) >= 0 {
		return nil, domain.ErrInvalidRequest
	}
	return &Client{endpoint: "https://api.telegram.org", accountID: accountID, token: token, http: &http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 35 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 4, MaxIdleConnsPerHost: 4, MaxResponseHeaderBytes: 64 << 10}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) Close() error { c.http.CloseIdleConnections(); return nil }

func telegramID(raw string, negative bool) bool {
	id, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && id != 0 && (negative || id > 0) && strconv.FormatInt(id, 10) == raw
}

type apiEnvelope struct {
	OK         *bool           `json:"ok"`
	Result     json.RawMessage `json:"result"`
	ErrorCode  int             `json:"error_code"`
	Parameters struct {
		RetryAfter int64 `json:"retry_after"`
	} `json:"parameters"`
}
type httpResult struct {
	status   int
	envelope apiEnvelope
	failure  string
}

func decodeProvider(raw []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if err := d.Decode(target); err != nil {
		return domain.ErrInvalidRequest
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return domain.ErrInvalidRequest
	}
	return nil
}

func (c *Client) call(ctx context.Context, method string, body []byte) httpResult {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/bot"+c.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return httpResult{failure: "invalid_response"}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	// Never install an idempotency header or replayable body for an external write.
	request.GetBody = nil
	response, err := c.http.Do(request)
	if err != nil {
		return httpResult{failure: "transport_error"}
	}
	defer response.Body.Close()
	result := httpResult{status: response.StatusCode}
	media, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		result.failure = "invalid_response"
		return result
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil {
		result.failure = "transport_error"
		return result
	}
	if len(raw) > 64<<10 || decodeProvider(raw, &result.envelope) != nil || !validEnvelope(result.envelope) {
		result.failure = "invalid_response"
	}
	return result
}

func (c *Client) Verify(ctx context.Context) error {
	c.verified.Store(false)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result := c.call(ctx, "getMe", []byte(`{}`))
	if result.failure != "" || result.status != http.StatusOK || result.envelope.OK == nil || !*result.envelope.OK {
		return errors.New("telegram identity unavailable")
	}
	var bot struct {
		ID    int64 `json:"id"`
		IsBot bool  `json:"is_bot"`
	}
	if decodeProvider(result.envelope.Result, &bot) != nil || !bot.IsBot || strconv.FormatInt(bot.ID, 10) != c.accountID {
		return errors.New("telegram identity mismatch")
	}
	c.verified.Store(true)
	return nil
}

func validEnvelope(e apiEnvelope) bool {
	if e.OK == nil || e.Parameters.RetryAfter < 0 {
		return false
	}
	hasResult := len(e.Result) != 0 && string(bytes.TrimSpace(e.Result)) != "null"
	if *e.OK {
		return hasResult && e.ErrorCode == 0 && e.Parameters.RetryAfter == 0
	}
	return !hasResult && e.ErrorCode > 0
}
