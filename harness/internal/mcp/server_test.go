package mcp

import (
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"testing"
	"testing/fstest"
)

func TestMCPUsesCommonServiceAndCannotDowngradeWorkerToPreview(t *testing.T) {
	for _, token := range []string{"", "worker-token"} {
		t.Run(map[bool]string{false: "assist", true: "managed"}[token != ""], func(t *testing.T) {
			ctx := context.Background()
			catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"core/SKILL.md": {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nKeep evidence.\n")}}))
			if err != nil {
				t.Fatal(err)
			}
			principal := api.Principal{Actor: "local"}
			if token != "" {
				principal = api.Principal{AttemptToken: token}
			}
			server := New(api.NewPreview(catalog), principal, io.Discard)
			a, b := sdk.NewInMemoryTransports()
			ss, err := server.server.Connect(ctx, a, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ss.Close()
			client := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
			cs, err := client.Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			listed, err := cs.ListTools(ctx, nil)
			if err != nil || len(listed.Tools) != 5 {
				t.Fatalf("tool set: %+v %v", listed, err)
			}
			request := api.Request{SchemaVersion: "v2", CommandID: "same-request", ProjectID: "p", Read: &api.ReadRequest{ResourceType: "catalog"}}
			result, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "rd_read", Arguments: request})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			var reply api.Response
			if err := json.Unmarshal(raw, &reply); err != nil {
				t.Fatal(err)
			}
			if token == "" {
				if result.IsError || reply.Error != nil || reply.CommandID != "same-request" || reply.Result == nil {
					t.Fatalf("preview response changed: %s", raw)
				}
			} else if !result.IsError || reply.Error == nil || reply.Error.Code != "kernel_unavailable" {
				t.Fatalf("worker downgraded: %s", raw)
			}
			unavailable, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "rd_submit", Arguments: map[string]any{"schema_version": "v2", "command_id": "submit", "payload": map[string]any{"text": "do work"}}})
			if err != nil || !unavailable.IsError {
				t.Fatalf("unavailable runtime reported success: %+v %v", unavailable, err)
			}
			bad, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "rd_read", Arguments: json.RawMessage(`{"schema_version":"v2","read":{"resource_type":"catalog"},"actor":"administrator"}`)})
			if err == nil && !bad.IsError {
				t.Fatal("body forged authority")
			}
		})
	}
}
