package localexec

import (
	"net"
	"net/url"
	"strconv"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// BindMCP binds the daemon's actual listener exactly once, before dispatch starts.
// A new ephemeral listen port after restart belongs to a new Executor instance.
func (e *Executor) BindMCP(endpoint string) error {
	if !e.config.ManagedMCP {
		return domain.ErrUnsupported
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.Path != "/mcp" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawPath != "" {
		return domain.ErrInvalidRequest
	}
	ip := net.ParseIP(parsed.Hostname())
	port, err := strconv.Atoi(parsed.Port())
	if ip == nil || !ip.IsLoopback() || err != nil || port < 1 || port > 65535 {
		return domain.ErrInvalidRequest
	}
	if !e.mcpEndpoint.CompareAndSwap(nil, &endpoint) {
		return domain.ErrConflict
	}
	return nil
}

func (e *Executor) mcpReady(policy domain.RolePolicy) bool {
	return !policy.RequireMCP || (e.config.ManagedMCP && e.mcpEndpoint.Load() != nil)
}
