package mcp

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func publishedSchema(t *testing.T, principal api.Principal, name string) *jsonschema.Resolved {
	t.Helper()
	ctx := context.Background()
	server := New(api.NewPreview(nil), principal, io.Discard)
	a, b := sdk.NewInMemoryTransports()
	ss, err := server.server.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := sdk.NewClient(&sdk.Implementation{Name: "schema-client", Version: "1"}, nil)
	session, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Name != name {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema jsonschema.Schema
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	t.Fatal("missing tool", name)
	return nil
}

func TestManagedSubmitEnvelope(t *testing.T) {
	managed := publishedSchema(t, api.Principal{AttemptToken: "fixture"}, "rd_submit")
	owner := publishedSchema(t, api.Principal{Actor: "owner"}, "rd_submit")
	req := map[string]any{"schema_version": "v2", "command_id": "case"}
	for _, report := range []map[string]any{
		{"schema_version": "v2", "intent": "completed"},
		{"schema_version": "v2", "role": "reviewer-a", "result": "PASS"},
	} {
		req["payload"] = report
		if err := managed.Validate(req); err != nil {
			t.Fatal(report, err)
		}
		req["payload"] = map[string]any{"report": report}
		if managed.Validate(req) == nil {
			t.Fatal("wrapped report admitted", report)
		}
	}
	req["payload"] = map[string]any{"text": "question"}
	if owner.Validate(req) != nil || managed.Validate(req) == nil {
		t.Fatal("operator goal confused with attempt report")
	}
}

func TestPublishedMCPReadSchemaAcceptsTheFeedbackRequestDTO(t *testing.T) {
	resolved := publishedSchema(t, api.Principal{Actor: "owner"}, "rd_read")
	request := api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "feedback", FeedbackID: "record-id"}}
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(encoded, &value); err != nil {
		t.Fatal(err)
	}
	if err := resolved.Validate(value); err != nil {
		t.Fatal("published schema rejects API request", err)
	}
	value["actor"] = "forged-owner"
	if err := resolved.Validate(value); err == nil {
		t.Fatal("schema permits caller authority")
	}
}
