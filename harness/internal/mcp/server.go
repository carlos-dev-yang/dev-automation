// Package mcp is the sole boundary for the official MCP SDK. It delegates tool
// semantics to the same API used by CLI/HTTP, never a private store or dispatcher.
package mcp

import (
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"log/slog"
)

type Invoker interface {
	Invoke(context.Context, string, api.Request, api.Principal) (any, error)
}
type Server struct {
	server    *sdk.Server
	invoke    Invoker
	principal api.Principal
}

func New(service Invoker, principal api.Principal, logs io.Writer) *Server {
	s := &Server{invoke: service, principal: principal}
	s.server = sdk.NewServer(&sdk.Implementation{Name: "rd-harness", Version: "v2.4-dev"}, &sdk.ServerOptions{Logger: slog.New(slog.NewTextHandler(logs, nil)), Instructions: "Use the shared harness API. Preview skill responses are unapproved. Execution operations require an active kernel; kernel_unavailable is not acceptance or completion."})
	descriptions := map[string]string{
		"guide":  "Get the current Attempt fixed skill bundle (omit guide/payload fields), or an explicitly unapproved standalone preview with guide selection fields.",
		"read":   "Read the fixed bundle reference or authorized state. Standalone mode supports catalog and preview reference only.",
		"check":  "Request checks through the active kernel. Unavailable in standalone preview mode.",
		"submit": "Submit a user goal, or a managed worker-v2 or evaluation-v2 report in payload with a stable command_id and the issued role. A receipt stops the worker for collection; it is not completion or PASS.",
		"report": "Record feedback through the active kernel. Unavailable in standalone mode; does not approve edits or activate skills.",
	}
	for _, command := range []string{"guide", "read", "check", "submit", "report"} {
		schema, description := requestSchema, descriptions[command]
		if command == "submit" && principal.AttemptToken != "" {
			schema = managedSubmitSchema
			description = "Submit the issued report directly as payload, with schema_version v2 inside both request and payload. Do not wrap it in a report field. Reuse the stable command_id for identical retries. A receipt is not completion or PASS."
		}
		s.server.AddTool(&sdk.Tool{Name: "rd_" + command, Description: description, InputSchema: json.RawMessage(schema)}, s.handler(command))
	}
	return s
}
func (s *Server) handler(command string) sdk.ToolHandler {
	return func(ctx context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		var body api.Request
		if err := domain.DecodeStrict(request.Params.Arguments, &body); err != nil {
			return toolResult(api.ErrorResponse("", err))
		}
		if s.invoke == nil {
			return toolResult(api.ErrorResponse(body.CommandID, api.ErrKernelUnavailable))
		}
		result, err := s.invoke.Invoke(kernel.WithMCP(ctx), command, body, s.principal)
		if err != nil {
			return toolResult(api.ErrorResponse(body.CommandID, err))
		}
		return toolResult(api.Response{SchemaVersion: "v2", CommandID: body.CommandID, Result: result})
	}
}
func toolResult(response api.Response) (*sdk.CallToolResult, error) {
	raw, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	switch response.Result.(type) {
	case api.ManagedGuideResult, api.ManagedReference:
		return &sdk.CallToolResult{StructuredContent: response, Content: []sdk.Content{}}, nil
	}
	return &sdk.CallToolResult{IsError: response.Error != nil, StructuredContent: response, Content: []sdk.Content{&sdk.TextContent{Text: string(raw)}}}, nil
}
func (s *Server) Run(ctx context.Context, input io.ReadCloser, output io.WriteCloser) error {
	return s.server.Run(ctx, &sdk.IOTransport{Reader: input, Writer: output, MaxLineLength: 2 << 20})
}

const requestSchema = `{
 "type":"object","additionalProperties":false,
 "required":["schema_version"],
 "properties":{
 "schema_version":{"type":"string","const":"v2"},
 "command_id":{"type":"string"},"project_id":{"type":"string"},
 "guide":{"$ref":"#/$defs/guide"},
 "read":{"type":"object","additionalProperties":false,"properties":{
  "offset":{"type":"integer","minimum":0},"limit":{"type":"integer","minimum":1},"reason":{"type":"string"},"feedback_id":{"type":"string"},"run_id":{"type":"string"},"resource_type":{"type":"string"},"skill_id":{"type":"string"},"path":{"type":"string"},"bundle_id":{"type":"string"},"guide":{"$ref":"#/$defs/guide"}
 }},
 "payload":{"type":"object"}
 },
 "$defs":{"guide":{"type":"object","additionalProperties":false,"properties":{
 "role":{"type":"string"},"stage":{"type":"string"},"stack":{"type":"string"},"service_type":{"type":"string"},"channel":{"type":"string","enum":["dev","prod"]},"required_ids":{"type":"array","items":{"type":"string"}},"context_budget_bytes":{"type":"integer","minimum":1,"maximum":4194304},"auto_select":{"type":"boolean"}
 }}}
}`

// The kernel selects the role-specific report contract from the persisted attempt.
const managedSubmitSchema = `{
 "type":"object","additionalProperties":false,
 "required":["schema_version","command_id","payload"],
 "properties":{
  "schema_version":{"type":"string","const":"v2"},
  "command_id":{"type":"string","minLength":1,"maxLength":256},
  "project_id":{"type":"string"},
  "payload":{"type":"object","required":["schema_version"],
    "properties":{"schema_version":{"type":"string","const":"v2"}},
    "anyOf":[{"required":["intent"]},{"required":["role","result"]}],
    "not":{"required":["report"]}}
 }
}`
