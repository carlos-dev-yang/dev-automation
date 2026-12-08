// Package github implements bounded provider observations. It neither grants
// execution authority nor interprets PR data as a harness acceptance verdict.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const apiVersion = "2026-03-10"
const maxResponseBytes = 2 << 20

type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

// New constructs the GitHub.com read capability. Provider credentials belong to
// the host composition root, never worker input. Enterprise hosts are unsupported.
func New(token string) (*Client, error) {
	if len(token) > 4096 || strings.IndexFunc(token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return nil, domain.ErrInvalidRequest
	}
	return &Client{endpoint: "https://api.github.com", token: token, http: &http.Client{
		Timeout:       10 * time.Second,
		Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 4, MaxIdleConnsPerHost: 4, MaxResponseHeaderBytes: 64 << 10},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Client) Close() error { c.http.CloseIdleConnections(); return nil }

func (c *Client) ReadPR(ctx context.Context, request domain.PRReadRequest) (domain.PRObservation, error) {
	if !validRequest(request) {
		return domain.PRObservation{}, domain.ErrInvalidRequest
	}
	endpoint := c.endpoint + "/repos/" + request.Repository.Owner + "/" + request.Repository.Name + "/pulls/" + strconv.FormatInt(request.Number, 10)
	var dto pullRequest
	if err := c.readJSON(ctx, endpoint, &dto); err != nil {
		return domain.PRObservation{}, err
	}
	return dto.observation(request, time.Now().UnixMilli())
}
func validRequest(r domain.PRReadRequest) bool { return r.Repository.Valid() && r.Number > 0 }
func (c *Client) readJSON(ctx context.Context, endpoint string, target any) error {
	return c.requestJSON(ctx, http.MethodGet, endpoint, nil, http.StatusOK, target)
}
func (c *Client) requestJSON(ctx context.Context, method, endpoint string, payload []byte, expectedStatus int, target any) error {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return &domain.PRReadFailure{Code: "invalid_request"}
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", apiVersion)
	request.Header.Set("User-Agent", "rd-harness")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &domain.PRReadFailure{Code: "unavailable"}
	}
	defer response.Body.Close()
	if response.StatusCode != expectedStatus {
		return responseFailure(response)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &domain.PRReadFailure{Code: "unavailable"}
	}
	if len(data) > maxResponseBytes {
		return &domain.PRReadFailure{Code: "response_too_large"}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	// Provider schemas allow additive fields. Required facts are validated below;
	// an additional JSON document is not an additive field and is rejected.
	if err := decoder.Decode(target); err != nil {
		return &domain.PRReadFailure{Code: "invalid_response"}
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return &domain.PRReadFailure{Code: "invalid_response"}
	}
	return nil
}
func responseFailure(r *http.Response) error {
	code := "unavailable"
	switch r.StatusCode {
	case http.StatusUnauthorized:
		code = "unauthorized"
	case http.StatusForbidden, http.StatusNotFound:
		code = "inaccessible"
	case http.StatusTooManyRequests:
		code = "rate_limited"
	}
	if r.StatusCode == http.StatusForbidden && (r.Header.Get("X-RateLimit-Remaining") == "0" || r.Header.Get("Retry-After") != "") {
		code = "rate_limited"
	}
	return &domain.PRReadFailure{Code: code}
}
