// This test-only provider consumes real argv/env and uses the official SDK. It
// deliberately emits no CLI report file: the receipt must survive child stop.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type authTransport struct {
	base  http.RoundTripper
	token string
}

func (t authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(r)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if os.Getenv("HARNESS_USAGE_FIXTURE") == "1" {
		fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":4}}`)
	}
}
func run() error {
	value := func(key string) string {
		i := slices.Index(os.Args, key)
		if i < 0 || i+1 >= len(os.Args) {
			return ""
		}
		return os.Args[i+1]
	}
	advisoryOnly := os.Getenv("HARNESS_ADVISORY_ONLY") == "1"
	prompt, err := io.ReadAll(io.LimitReader(os.Stdin, 4<<20))
	if err != nil {
		return err
	}
	var policy domain.RolePolicy
	if err := promptField(prompt, "Role policy: ", &policy); err != nil {
		return err
	}
	if value("-s") != "read-only" && !((advisoryOnly || policy.Mode == "work") && value("-s") == "workspace-write") {
		return fmt.Errorf("unexpected sandbox")
	}
	var endpoint, bearerEnv string
	for _, arg := range os.Args {
		if v, ok := strings.CutPrefix(arg, "mcp_servers.rd_harness.url="); ok {
			endpoint, _ = strconv.Unquote(v)
		}
		if v, ok := strings.CutPrefix(arg, "mcp_servers.rd_harness.bearer_token_env_var="); ok {
			bearerEnv, _ = strconv.Unquote(v)
		}
	}
	if endpoint == "" || bearerEnv != "RD_ATTEMPT_TOKEN" || os.Getenv(bearerEnv) == "" {
		return fmt.Errorf("managed MCP config missing")
	}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := sdk.NewClient(&sdk.Implementation{Name: "fixture-provider", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: authTransport{transport, os.Getenv(bearerEnv)}}}, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	guide, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_guide", Arguments: api.Request{SchemaVersion: "v2"}})
	if err != nil {
		return err
	}
	if guide.IsError {
		return fmt.Errorf("guide rejected: %v", guide.Content)
	}
	raw, err := json.Marshal(guide.StructuredContent)
	if err != nil {
		return err
	}
	var envelope struct {
		Result api.ManagedGuideResult `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	if envelope.Result.Binding.RunID == "" || envelope.Result.Preview || !strings.Contains(envelope.Result.Bundle.Must, "Read the fixed source.") {
		return fmt.Errorf("wrong fixed guide")
	}
	if bytes.Contains(prompt, []byte("Read the fixed source.")) || len(envelope.Result.ReportSchema) == 0 {
		return fmt.Errorf("wrong delivery channel")
	}
	if len(envelope.Result.Bundle.References) > 0 {
		if err := optionalReads(ctx, session, envelope.Result.Bundle.ID); err != nil {
			return err
		}
	}
	if advisoryOnly {
		return checkDirtyWork(ctx, session)
	}
	if os.Getenv("HARNESS_ADVISORY_HELPER") != "" && policy.Mode == "work" {
		if err := os.WriteFile(filepath.Join(value("-C"), "source.txt"), []byte("changed source answer\n"), 0600); err != nil {
			return err
		}
		if err := checkDirtyWork(ctx, session); err != nil {
			return err
		}
	}
	if policy.Mode == "work" || policy.Mode == "evaluate" {
		report, err := mutationReport(prompt, policy, value("-C"))
		if err != nil {
			return err
		}
		return submitReport(ctx, session, report)
	}
	if err := sendFeedback(ctx, session); err != nil {
		return err
	}
	source, err := os.ReadFile(filepath.Join(value("-C"), "source.txt"))
	if err != nil {
		return err
	}
	report := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "MCP source answer", ProgressRef: "answer", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "text", Content: string(source)}}
	return submitReport(ctx, session, report)
}

func submitReport(ctx context.Context, session *sdk.ClientSession, report any) error {
	payload, err := domain.EncodeStrict(report)
	if err != nil {
		return err
	}
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_submit", Arguments: api.Request{SchemaVersion: "v2", CommandID: "mcp-worker-result", Payload: payload}})
	if err != nil {
		return err
	}
	if result.IsError {
		return fmt.Errorf("submission rejected: %v", result.Content)
	}
	return nil
}

func promptField(prompt []byte, prefix string, value any) error {
	for _, row := range strings.Split(string(prompt), "\n") {
		if tail, ok := strings.CutPrefix(row, prefix); ok {
			return json.Unmarshal([]byte(tail), value)
		}
	}
	return fmt.Errorf("missing prompt field %s", prefix)
}

// The fixture operates on the actual candidate and submits through MCP only.
// Each independent evaluator gets its own process, binding and receipt.
func mutationReport(prompt []byte, policy domain.RolePolicy, directory string) (any, error) {
	const content = "changed source answer\n"
	if policy.Mode == "work" {
		for _, revision := range []string{"intermediate\n", content} {
			if err := os.WriteFile(filepath.Join(directory, "source.txt"), []byte(revision), 0600); err != nil {
				return nil, err
			}
			for _, args := range [][]string{{"add", "source.txt"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "-c", "commit.gpgsign=false", "commit", "-m", "MCP change"}} {
				cmd := exec.Command("/usr/bin/git", args...)
				cmd.Dir = directory
				if out, err := cmd.CombinedOutput(); err != nil {
					return nil, fmt.Errorf("git: %s: %w", out, err)
				}
			}
		}
		return domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "MCP change", ProgressRef: "committed", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}}, nil
	}
	data, err := os.ReadFile(filepath.Join(directory, "source.txt"))
	if err != nil || string(data) != content {
		return nil, fmt.Errorf("candidate content mismatch: %v", err)
	}
	var target domain.Target
	var binding domain.ExecutionBinding
	var requirements []string
	for prefix, value := range map[string]any{"Frozen target: ": &target, "Execution binding: ": &binding, "Acceptance requirements: ": &requirements} {
		if err := promptField(prompt, prefix, value); err != nil {
			return nil, err
		}
	}
	_, tail, ok := bytes.Cut(prompt, []byte("Explicit progress/evidence summary (acceptance):\n"))
	if !ok {
		return nil, fmt.Errorf("missing acceptance evidence")
	}
	var encoded string
	if err := json.Unmarshal(bytes.SplitN(tail, []byte("\n"), 2)[0], &encoded); err != nil {
		return nil, err
	}
	var summary struct {
		Original    string               `json:"original"`
		Corrections []domain.Correction  `json:"corrections"`
		Candidate   domain.Candidate     `json:"candidate"`
		Checks      []domain.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal([]byte(encoded), &summary); err != nil {
		return nil, err
	}
	if !summary.Candidate.Target.Equal(target) || len(summary.Checks) != 1 || summary.Checks[0].Verdict != domain.Pass {
		return nil, fmt.Errorf("unverified candidate")
	}
	return domain.Report{Comparison: &domain.IntentComparison{Original: summary.Original, Answers: func() []string {
		a := []string{}
		for _, d := range summary.Corrections {
			a = append(a, d.Answer)
		}
		return a
	}(), Batch: binding.BatchID, Producer: summary.Candidate.AttemptID, Observed: summary.Checks[0].Output.ID, Assessment: "Fixture inspected the frozen artifact or checked the requested file contents against the accepted target."}, SchemaVersion: "v2", Role: policy.Role, Target: target, ContractHash: binding.PlanHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: requirements, Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{summary.Candidate.Manifest.ID, summary.Checks[0].Output.ID}}, nil
}

func checkDirtyWork(ctx context.Context, session *sdk.ClientSession) error {
	for range 2 {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_check", Arguments: api.Request{SchemaVersion: "v2", CommandID: "dirty-check", Payload: []byte(`{"check_id":"content"}`)}})
		if err != nil {
			return err
		}
		if result.IsError {
			return fmt.Errorf("check rejected: %v", result.Content)
		}
		raw, err := json.Marshal(result.StructuredContent)
		if err != nil {
			return err
		}
		var response struct {
			Result domain.AdvisoryCheck `json:"result"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			return err
		}
		c := response.Result
		if c.Status != "succeeded" || c.Result == nil || !c.Result.Advisory || c.Result.Verdict != domain.Pass || c.Result.Target.Valid() || c.Result.ObservedSource == nil || !c.Result.ObservedSource.Dirty {
			return fmt.Errorf("wrong advisory result: %s", raw)
		}
	}
	return nil
}

func sendFeedback(ctx context.Context, session *sdk.ClientSession) error {
	payload, err := domain.EncodeStrict(domain.FeedbackBody{Category: "tool", Summary: "source observation", Details: "A possible improvement; no automatic rule change requested.", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		return err
	}
	for range 2 {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_report", Arguments: api.Request{SchemaVersion: "v2", CommandID: "mcp-observation", Payload: payload}})
		if err != nil {
			return err
		}
		if result.IsError {
			return fmt.Errorf("feedback rejected: %v", result.Content)
		}
	}
	return nil
}

func optionalReads(ctx context.Context, session *sdk.ClientSession, id string) error {
	ref := api.ReadRequest{ResourceType: "reference", SkillID: "base", Path: "references/info.md", BundleID: id, Offset: 1, Limit: 2}
	for _, tc := range []struct {
		command string
		read    api.ReadRequest
		want    string
	}{
		{"ref", ref, "bc"}, {"ref", ref, "bc"},
		{"ref", api.ReadRequest{ResourceType: "reference", SkillID: "base", Path: "references/info.md", BundleID: id}, ""},
		{"bad", api.ReadRequest{ResourceType: "reference", SkillID: "base", Path: "references/info.md", BundleID: "other"}, ""},
		{"optional", api.ReadRequest{ResourceType: "skill", SkillID: "shared", Reason: "cross-check", BundleID: id}, "Optional guide."},
	} {
		res, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "rd_read", Arguments: api.Request{SchemaVersion: "v2", CommandID: tc.command, Read: &tc.read}})
		if err != nil {
			return err
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil || res.IsError != (tc.want == "") || !strings.Contains(string(raw), tc.want) {
			return fmt.Errorf("read %s failed", tc.command)
		}
	}
	return nil
}
