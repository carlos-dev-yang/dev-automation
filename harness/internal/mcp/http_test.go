package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpPrincipalRecorder struct {
	mu        sync.Mutex
	principal api.Principal
	calls     int
}

func (r *mcpPrincipalRecorder) Invoke(_ context.Context, command string, req api.Request, p api.Principal) (any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.principal = p
	r.calls++
	if command != "guide" || req.SchemaVersion != "v2" {
		return nil, domain.ErrInvalidRequest
	}
	return map[string]string{"scope": "current-attempt"}, nil
}

type bearerTransport struct {
	token *atomic.Value
	base  http.RoundTripper
}

func (r bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+r.token.Load().(string))
	return r.base.RoundTrip(clone)
}
func TestStreamableMCPAuthenticatesEveryRequestWithoutStickyWorkerAuthority(t *testing.T) {
	recorder := &mcpPrincipalRecorder{}
	active := atomic.Bool{}
	active.Store(true)
	handler, err := NewHTTP(recorder, func(_ context.Context, token string) (api.Principal, error) {
		if !active.Load() || (token != "worker-one" && token != "worker-two") {
			return api.Principal{}, domain.ErrUnauthorized
		}
		return api.Principal{AttemptToken: token}, nil
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	token := &atomic.Value{}
	token.Store("worker-one")
	base := &http.Transport{}
	defer base.CloseIdleConnections()
	client := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{Endpoint: server.URL, HTTPClient: &http.Client{Transport: bearerTransport{token, base}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func() (*sdk.CallToolResult, error) {
		return session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_guide", Arguments: api.Request{SchemaVersion: "v2"}})
	}
	if result, err := call(); err != nil || result.IsError {
		t.Fatal(result, err)
	}
	token.Store("worker-two")
	if result, err := call(); err != nil || result.IsError {
		t.Fatal(result, err)
	}
	recorder.mu.Lock()
	principal, calls := recorder.principal, recorder.calls
	recorder.mu.Unlock()
	if principal.AttemptToken != "worker-two" || principal.Actor != "" || calls != 2 {
		t.Fatal("session reused previous authority", principal, calls)
	}
	active.Store(false)
	if result, err := call(); err == nil && !result.IsError {
		t.Fatal("revoked bearer still invokes")
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if recorder.calls != calls {
		t.Fatal("unauthenticated tool dispatched")
	}
}
