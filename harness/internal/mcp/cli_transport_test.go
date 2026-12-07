package mcp_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/app"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIStdioUsesOnlyProtocolFramesAndClosesOnClientEOF(t *testing.T) {
	t.Setenv("RD_ATTEMPT_TOKEN", "")
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "core"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "core", "SKILL.md"), []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nKeep evidence.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	serverInput, clientOutput := io.Pipe()
	clientInput, serverOutput := io.Pipe()
	defer serverInput.Close()
	defer clientOutput.Close()
	defer clientInput.Close()
	defer serverOutput.Close()
	var logs bytes.Buffer
	ended := make(chan int, 1)
	go func() {
		code := app.RunCLI(ctx, []string{"mcp", "--skills-root", root}, serverInput, serverOutput, &logs)
		serverInput.Close()
		serverOutput.Close()
		ended <- code
	}()
	client := sdk.NewClient(&sdk.Implementation{Name: "stdio-fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &sdk.IOTransport{Reader: clientInput, Writer: clientOutput}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_read", Arguments: map[string]any{"schema_version": "v2", "read": map[string]any{"resource_type": "catalog"}}})
	if err != nil || result.IsError {
		t.Fatalf("stdio failed: %+v %v", result, err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-ended:
		if code != 0 {
			t.Fatalf("CLI code %d logs %s", code, logs.String())
		}
	case <-ctx.Done():
		t.Fatal("MCP did not stop on EOF")
	}
}

func TestCLIStdioProxiesThroughDaemonWithoutLocalSkillCatalog(t *testing.T) {
	t.Setenv("RD_ATTEMPT_TOKEN", "")
	token := strings.Repeat("s", 32)
	t.Setenv("TEST_OPERATOR_TOKEN", token)
	authenticated := make(chan bool, 1)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authenticated <- r.Header.Get("Authorization") == "Bearer "+token && r.URL.Path == "/v1/read"
		_, _ = w.Write([]byte(`{"schema_version":"v2","command_id":"remote","result":{"run":{"id":"one","status":"planning"}}}`))
	}))
	defer remote.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	serverInput, clientOutput := io.Pipe()
	clientInput, serverOutput := io.Pipe()
	defer serverInput.Close()
	defer clientOutput.Close()
	defer clientInput.Close()
	defer serverOutput.Close()
	var logs bytes.Buffer
	ended := make(chan int, 1)
	go func() {
		code := app.RunCLI(ctx, []string{"mcp", "--endpoint", remote.URL, "--token-env", "TEST_OPERATOR_TOKEN"}, serverInput, serverOutput, &logs)
		serverInput.Close()
		serverOutput.Close()
		ended <- code
	}()
	client := sdk.NewClient(&sdk.Implementation{Name: "proxy-fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &sdk.IOTransport{Reader: clientInput, Writer: clientOutput}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_read", Arguments: map[string]any{"schema_version": "v2", "command_id": "remote", "read": map[string]any{"resource_type": "run", "run_id": "one"}}})
	if err != nil || result.IsError {
		t.Fatalf("MCP proxy failed: %+v %v", result, err)
	}
	if !<-authenticated {
		t.Fatal("MCP created independent authority")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-ended:
		if code != 0 {
			t.Fatalf("MCP exit %d: %s", code, logs.String())
		}
	case <-ctx.Done():
		t.Fatal("proxy did not join")
	}
}
