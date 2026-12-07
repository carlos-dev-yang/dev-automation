package localexec

import (
	"testing"
)

func TestMCPBindingCannotRedirectWorkerCredentials(t *testing.T) {
	e := &Executor{config: Config{ManagedMCP: true}}
	for _, endpoint := range []string{"http://example.com/mcp", "http://127.0.0.1:0/mcp", "http://user:secret@127.0.0.1:80/mcp", "http://127.0.0.1:80/else", "http://127.0.0.1:80/mcp?token=secret"} {
		if err := e.BindMCP(endpoint); err == nil {
			t.Fatal("unsafe endpoint accepted", endpoint)
		}
	}
	if err := e.BindMCP("http://127.0.0.1:12345/mcp"); err != nil {
		t.Fatal(err)
	}
	if err := e.BindMCP("http://127.0.0.1:23456/mcp"); err == nil {
		t.Fatal("live credential destination rebound")
	}
	disabled := &Executor{}
	if disabled.Capability().ManagedMCP {
		t.Fatal("unconfigured capability advertised")
	}
	if err := disabled.BindMCP("http://127.0.0.1:12345/mcp"); err == nil {
		t.Fatal("disabled executor bound MCP")
	}
}
