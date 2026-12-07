package mcp

import (
	"context"
	"io"
	"net/http"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type principalKey struct{}

// NewHTTP uses the official SDK's stateless Streamable HTTP transport. Tool
// authority belongs to each authenticated request, not an MCP session cookie.
func NewHTTP(service Invoker, authenticate protocol.Authenticate, logs io.Writer) (http.Handler, error) {
	if service == nil || authenticate == nil || logs == nil {
		return nil, domain.ErrInvalidRequest
	}
	transport := sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		principal, ok := r.Context().Value(principalKey{}).(api.Principal)
		if !ok {
			return nil
		}
		return New(service, principal, logs).server
	}, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 1 << 20})
	authenticated := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, err := protocol.AuthenticateRequest(authenticate, r)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		transport.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)))
	})
	return http.NewCrossOriginProtection().Handler(authenticated), nil
}
