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

func TestPublishedMCPReadSchemaAcceptsTheFeedbackRequestDTO(t *testing.T) {
	ctx := context.Background()
	server := New(api.NewPreview(nil), api.Principal{Actor: "owner"}, io.Discard)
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
		if tool.Name != "rd_read" {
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
		return
	}
	t.Fatal("rd_read missing")
}
