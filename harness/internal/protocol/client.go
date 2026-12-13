package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type Client struct {
	base, token string
	http        *http.Client
}

func NewClient(endpoint, token string) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, domain.ErrInvalidRequest
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() || token == "" || strings.ContainsAny(token, " \t\r\n\x00") {
		return nil, domain.ErrInvalidRequest
	}
	transport := &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 10 * time.Second}
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Client{strings.TrimSuffix(endpoint, "/"), token, client}, nil
}
func (c *Client) Close() { c.http.CloseIdleConnections() }
func (c *Client) Invoke(ctx context.Context, command string, request api.Request) (api.Response, error) {
	if !slices.Contains([]string{"guide", "read", "check", "submit", "report"}, command) {
		return api.Response{}, domain.ErrUnsupported
	}
	response, err := c.call(ctx, "/v1/"+command, request)
	if err == nil && response.Error == nil && response.CommandID != request.CommandID {
		return api.Response{}, domain.ErrConflict
	}
	return response, err
}
func (c *Client) Control(ctx context.Context, action string, request api.ControlRequest) (api.Response, error) {
	if !validControlAction(action) {
		return api.Response{}, domain.ErrUnsupported
	}
	if action == "observe_server_checks" || action == "accept_pr_ready" {
		return c.serverChecksCall(ctx, action, request)
	}
	return c.call(ctx, "/v1/run/"+action, request)
}

// A per-call transport preserves ordinary request deadlines and avoids
// mutating a shared client while other controls are in flight.
func (c *Client) serverChecksCall(ctx context.Context, action string, request api.ControlRequest) (api.Response, error) {
	return c.boundedCall(ctx, "/v1/run/"+action, request)
}
func (c *Client) boundedCall(ctx context.Context, path string, request any) (api.Response, error) {
	transport, ok := c.http.Transport.(*http.Transport)
	if !ok {
		return api.Response{}, domain.ErrUnsupported
	}
	bounded := transport.Clone()
	bounded.ResponseHeaderTimeout = serverChecksResponseTimeout
	defer bounded.CloseIdleConnections()
	client := *c.http
	client.Transport, client.Timeout = bounded, serverChecksResponseTimeout
	return c.callUsing(ctx, path, request, &client)
}
func (c *Client) call(ctx context.Context, path string, body any) (result api.Response, outErr error) {
	if path == "/v1/submit" || path == "/v1/admin/propose-goal" {
		return c.boundedCall(ctx, path, body)
	}
	return c.callUsing(ctx, path, body, c.http)
}

func (c *Client) callUsing(ctx context.Context, path string, body any, client *http.Client) (result api.Response, outErr error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return result, err
	}
	if len(raw) > 1<<20 {
		return result, domain.ErrInvalidRequest
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return result, domain.ErrInvalidRequest
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return result, errors.New("daemon request failed")
	}
	defer func() { outErr = errors.Join(outErr, response.Body.Close()) }()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return result, domain.ErrConflict
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return result, domain.ErrEvidenceUnavailable
	}
	if err := domain.DecodeStrictBounded(data, &result, 4<<20); err != nil {
		return result, domain.ErrEvidenceUnavailable
	}
	if result.SchemaVersion != "v2" || (response.StatusCode != http.StatusOK && result.Error == nil) {
		return api.Response{}, domain.ErrConflict
	}
	return result, nil
}

func (c *Client) Admin(ctx context.Context, action string, request api.AdminRequest) (api.Response, error) {
	if !slices.Contains([]string{"read-chat", "propose-goal", "read-channel-reply", "channel-reply-history", "dispatch-channel-reply", "recover-channel-reply", "cancel-channel-reply", "prepare-channel-delivery", "read-channel-delivery", "dispatch-channel-delivery", "begin-channel-delivery", "record-channel-delivery", "recover-channel-delivery", "cancel-channel-delivery", "set-channel-binding", "read-channel-binding", "receive-channel-goal", "receive-channel-control", "observe-protection", "read-protection", "set-integration-policy", "read-integration-policy", "register-project", "register-sync-remote", "register-pr-repository", "activate", "import-skills", "import-settings", "activate-publication", "resume-publication", "publish-improvement", "read-publication", "triage-feedback", "review-finding", "read-finding", "finding-history", "propose-improvement", "read-proposal", "create-case", "read-case", "related-cases", "prepare-replay", "create-replay-plan", "read-replay-plan", "start-replay", "read-replay-execution", "collect-replay", "cancel-replay"}, action) {
		return api.Response{}, domain.ErrUnsupported
	}
	return c.call(ctx, "/v1/admin/"+action, request)
}
