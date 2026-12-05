package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
	rdmcp "github.com/carlos-dev-yang/dev-automation/harness/internal/mcp"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

type noopTransport struct{}

func (noopTransport) Send(_ context.Context, _ protocol.IngressMessage) (protocol.EgressMessage, error) {
	return protocol.EgressMessage{ProtocolVersion: protocol.Version, Text: "ok"}, nil
}
func (noopTransport) Subscribe(_ context.Context, _ string) (<-chan protocol.EgressMessage, error) {
	ch := make(chan protocol.EgressMessage)
	close(ch)
	return ch, nil
}
func (noopTransport) Health(_ context.Context) (protocol.HealthStatus, error) {
	return protocol.HealthStatus{Status: "ok", ProtocolVersion: protocol.Version}, nil
}

func setupMCPCapabilityService(t *testing.T) (*capability.LocalService, string) {
	t.Helper()
	workspace := t.TempDir()
	central := filepath.Join(workspace, "dev-automation")
	skillsDir := filepath.Join(central, "skills")

	writeSkill := func(name, status, stage, scope, body string) {
		dir := filepath.Join(skillsDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		md := "---\nname: " + name + "\ndescription: " + name + " description\nmetadata:\n  status: " + status + "\n  version: \"1.0\"\n  stages: [" + stage + "]\n  scopes: [" + scope + "]\n---\n" + body
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeSkill("design-data-model", "official", "stage-1", "core", "## Data Model\nDefine RLS.")
	writeSkill("impl-autonomous-slice", "official", "stage-2", "core", "## Slice\nOne sentence.")
	writeSkill("setup-go-guardrails", "draft", "stage-2", "stack:go", "## Go Guardrails\nUse verify-go.")
	writeSkill("eval-release-pr-gate", "official", "stage-3-a", "core", "## Gate A\nHard pass.")

	refDir := filepath.Join(skillsDir, "setup-go-guardrails", "references")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "lint.md"), []byte("# Lint Reference\nCheck depguard."), 0o644); err != nil {
		t.Fatal(err)
	}

	projDir := filepath.Join(workspace, "sample-go")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "rd-project.yaml"), []byte("project_id: sample-go\nprofile:\n  stacks: [go]\ncommands:\n  static_check: \"echo lint-ok\"\n  test: \"echo test-ok\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	svc := capability.NewLocalService(capability.Options{
		SkillsDir:      skillsDir,
		CentralRepoDir: central,
		DefaultChannel: "dev",
		Store:          st,
	})
	return svc, projDir
}

// VR-09 (In-Memory / stdio equivalent): verifies 5 narrow doors exposed and end-to-end tool calls.
func TestMCP_VR09_InMemoryNarrowDoors(t *testing.T) {
	svc, projDir := setupMCPCapabilityService(t)
	ctx := context.Background()

	srv := rdmcp.NewServer(svc)
	srvTransport, cliTransport := sdkmcp.NewInMemoryTransports()

	srvSession, err := srv.Connect(ctx, srvTransport, nil)
	if err != nil {
		t.Fatalf("server connect failed: %v", err)
	}
	defer func() { _ = srvSession.Close() }()

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cliSession, err := client.Connect(ctx, cliTransport, nil)
	if err != nil {
		t.Fatalf("client connect failed: %v", err)
	}
	defer func() { _ = cliSession.Close() }()

	toolsRes, err := cliSession.ListTools(ctx, &sdkmcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	var names []string
	for _, tl := range toolsRes.Tools {
		names = append(names, tl.Name)
	}
	sort.Strings(names)
	want := []string{"rd_check", "rd_guide", "rd_read", "rd_report", "rd_submit"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("expected narrow tools %v, got %v", want, names)
	}

	// 1) rd_guide auto-routes implementation intent + project profile
	guideRes, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_guide",
		Arguments: map[string]any{
			"project": "sample-go",
			"intent":  "HTTP 핸들러 구현",
		},
	})
	if err != nil || guideRes.IsError {
		t.Fatalf("rd_guide failed: err=%v res=%+v", err, guideRes)
	}
	guideText := extractFirstText(guideRes)
	if !strings.Contains(guideText, "setup-go-guardrails") || !strings.Contains(guideText, "impl-autonomous-slice") {
		t.Fatalf("expected composed go + core skills, got: %s", guideText)
	}

	// 2) rd_read reference valid + traversal blocked
	refRes, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_read",
		Arguments: map[string]any{
			"kind":  "reference",
			"skill": "setup-go-guardrails",
			"file":  "references/lint.md",
		},
	})
	if err != nil || refRes.IsError || !strings.Contains(extractFirstText(refRes), "Lint Reference") {
		t.Fatalf("rd_read reference failed: err=%v res=%+v", err, refRes)
	}

	badRef, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_read",
		Arguments: map[string]any{
			"kind":  "reference",
			"skill": "setup-go-guardrails",
			"file":  "../../AGENTS.md",
		},
	})
	if err != nil {
		t.Fatalf("unexpected protocol error on traversal: %v", err)
	}
	if !badRef.IsError {
		t.Fatal("expected IsError=true for path traversal attempt")
	}

	// 3) rd_check
	chkRes, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_check",
		Arguments: map[string]any{
			"project_path": projDir,
			"mode":         "fast",
		},
	})
	if err != nil || chkRes.IsError || !strings.Contains(extractFirstText(chkRes), "checks=PASS") {
		t.Fatalf("rd_check failed: err=%v text=%s", err, extractFirstText(chkRes))
	}

	// 4) rd_submit
	subRes, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_submit",
		Arguments: map[string]any{
			"source_project": "sample-go",
			"title":          "Automate release build check",
			"body":           "Add smoke test to release pipeline",
		},
	})
	if err != nil || subRes.IsError || !strings.Contains(extractFirstText(subRes), "orchestrator-queue") {
		t.Fatalf("rd_submit failed: err=%v text=%s", err, extractFirstText(subRes))
	}

	// 5) rd_report (frictionless MCP/CLI bug report) + rd_read(kind=report)
	repRes, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_report",
		Arguments: map[string]any{
			"message":         "rd_guide 파라미터 설명이 모호해서 사용이 불편함",
			"command_or_tool": "rd_guide",
			"source_project":  "sample-go",
		},
	})
	if err != nil || repRes.IsError || !strings.Contains(extractFirstText(repRes), "MCP/UX_FRICTION") {
		t.Fatalf("rd_report failed: err=%v text=%s", err, extractFirstText(repRes))
	}

	listRes, err := cliSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_read",
		Arguments: map[string]any{
			"kind":   "report",
			"target": "mcp",
			"status": "OPEN",
		},
	})
	if err != nil || listRes.IsError || !strings.Contains(extractFirstText(listRes), "rd_guide") {
		t.Fatalf("rd_read report failed: err=%v text=%s", err, extractFirstText(listRes))
	}
}

// VR-09 (Streamable HTTP): verifies Streamable HTTP MCP mounted at /mcp on protocol.Server with Bearer auth.
func TestMCP_VR09_StreamableHTTPMountedOnProtocolServer(t *testing.T) {
	svc, _ := setupMCPCapabilityService(t)

	protoSrv := protocol.NewServer(noopTransport{}, "tok-mcp", nil)
	protoSrv.SetCapabilities(svc)
	protoSrv.MountHandler("/mcp", rdmcp.NewHTTPHandler(svc))

	ts := httptest.NewServer(protoSrv.Handler())
	t.Cleanup(ts.Close)

	authClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			cloned := req.Clone(req.Context())
			cloned.Header.Set("Authorization", "Bearer tok-mcp")
			return http.DefaultTransport.RoundTrip(cloned)
		}),
	}

	ctx := context.Background()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "http-test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: authClient,
	}, nil)
	if err != nil {
		t.Fatalf("StreamableHTTP MCP connect failed: %v", err)
	}
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "rd_guide",
		Arguments: map[string]any{
			"intent": "DB 스키마 설계",
		},
	})
	if err != nil || res.IsError || !strings.Contains(extractFirstText(res), "design-data-model") {
		t.Fatalf("StreamableHTTP rd_guide failed: err=%v res=%+v", err, res)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func extractFirstText(res *sdkmcp.CallToolResult) string {
	if res == nil || len(res.Content) == 0 {
		return ""
	}
	if tc, ok := res.Content[0].(*sdkmcp.TextContent); ok {
		return tc.Text
	}
	return ""
}
