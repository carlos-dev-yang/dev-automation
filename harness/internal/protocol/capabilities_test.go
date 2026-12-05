package protocol_test

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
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

func TestCapabilitiesHTTP_RoundTrip(t *testing.T) {
	workspace := t.TempDir()
	central := filepath.Join(workspace, "dev-automation")
	skillsDir := filepath.Join(central, "skills")
	skillDir := filepath.Join(skillsDir, "setup-go-guardrails")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: setup-go-guardrails\ndescription: Go guardrails\nmetadata:\n  status: draft\n  version: \"1.0\"\n  stages: [stage-2, stage-3-a]\n  scopes: [stack:go]\n---\n## Rule\nRun verify-go."
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "lint.md"), []byte("# Lint Ref\nDetails"), 0o644); err != nil {
		t.Fatal(err)
	}

	projDir := filepath.Join(workspace, "demo-go")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "rd-project.yaml"), []byte("project_id: demo-go\nprofile:\n  stacks: [go]\ncommands:\n  static_check: \"echo ok\"\n  test: \"echo ok\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	capSvc := capability.NewLocalService(capability.Options{
		SkillsDir:      skillsDir,
		CentralRepoDir: central,
		DefaultChannel: "dev",
		Store:          st,
	})

	srv := protocol.NewServer(noopTransport{}, "secret-tok", nil)
	srv.SetCapabilities(capSvc)

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	ctx := context.Background()

	// Unauthorized client must fail.
	badClient := protocol.NewHTTPClient(ts.URL, "wrong")
	if _, err := badClient.Catalog(ctx, "dev"); err == nil {
		t.Fatal("expected unauthorized error")
	}

	client := protocol.NewHTTPClient(ts.URL, "secret-tok")

	cat, err := client.Catalog(ctx, "dev")
	if err != nil || cat.TotalSkills != 1 {
		t.Fatalf("Catalog failed: err=%v cat=%+v", err, cat)
	}

	bundle, err := client.Deliver(ctx, capability.DeliverInput{
		Domain:  "dev",
		Project: "demo-go",
		Caller:  "test-http",
	})
	if err != nil || len(bundle.SkillsApplied) != 1 {
		t.Fatalf("Deliver failed: err=%v applied=%+v", err, bundle.SkillsApplied)
	}

	refOut, err := client.ReadReference(ctx, capability.ReferenceInput{
		Skill: "setup-go-guardrails",
		File:  "references/lint.md",
	})
	if err != nil || !strings.Contains(refOut.Content, "Lint Ref") {
		t.Fatalf("ReadReference failed: err=%v out=%+v", err, refOut)
	}

	// Path traversal must return HTTP 400.
	if _, err := client.ReadReference(ctx, capability.ReferenceInput{
		Skill: "setup-go-guardrails",
		File:  "../../secret.txt",
	}); err == nil || !strings.Contains(err.Error(), "(400)") {
		t.Fatalf("expected 400 on path traversal, got %v", err)
	}

	verOut, err := client.Verify(ctx, capability.VerifyInput{
		ProjectPath: projDir,
		Mode:        "fast",
	})
	if err != nil || !verOut.Passed {
		t.Fatalf("Verify failed: err=%v out=%+v", err, verOut)
	}

	fbOut, err := client.ReportFeedback(ctx, capability.FeedbackInput{
		SourceProject: "demo-go",
		BundleID:      bundle.BundleID,
		Domain:        "dev",
		Category:      "skill_gap",
		Symptom:       "Need fuzzing timeout note",
	})
	if err != nil || fbOut.Duplicate {
		t.Fatalf("ReportFeedback failed: err=%v out=%+v", err, fbOut)
	}

	items, err := client.ListFeedback(ctx, "RECEIVED", 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListFeedback failed: err=%v items=%+v", err, items)
	}

	// Narrow 5-door HTTP round-trip: Guide, Submit, Report, Read, TriageReport
	gOut, err := client.Guide(ctx, capability.GuideInput{Project: "demo-go", Intent: "Go 린터 설정 구현"})
	if err != nil || gOut.RoutedDomain != "dev" || len(gOut.Bundle.SkillsApplied) != 1 {
		t.Fatalf("HTTP Guide failed: err=%v out=%+v", err, gOut)
	}

	subOut, err := client.Submit(ctx, capability.SubmitInput{
		SourceProject: "demo-go",
		Title:         "Run nightly audit",
		Body:          "Queue nightly audit task",
	})
	if err != nil || subOut.Item.RoutedPipeline != "orchestrator-queue" {
		t.Fatalf("HTTP Submit failed: err=%v out=%+v", err, subOut)
	}

	repOut, err := client.Report(ctx, capability.ReportInput{
		Message:       "rd-harness check 출력이 너무 길어 불편함",
		CommandOrTool: "rd-harness check",
		SourceProject: "demo-go",
	})
	if err != nil || repOut.Report.Target != "cli" {
		t.Fatalf("HTTP Report failed: err=%v out=%+v", err, repOut)
	}

	readRep, err := client.Read(ctx, capability.ReadInput{Kind: "report", Target: "cli", Status: "OPEN"})
	if err != nil || len(readRep.Reports) != 1 {
		t.Fatalf("HTTP Read(report) failed: err=%v out=%+v", err, readRep)
	}

	triOut, err := client.TriageReport(ctx, capability.TriageInput{
		ID:       repOut.Report.ID,
		Decision: "drop",
		Note:     "Intentional verbose default",
	})
	if err != nil || triOut.Report.Status != "DROPPED" {
		t.Fatalf("HTTP TriageReport failed: err=%v out=%+v", err, triOut)
	}
}
