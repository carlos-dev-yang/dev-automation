package capability

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

func setupTestEnv(t *testing.T) (*LocalService, *store.Store, string) {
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

	writeSkill("impl-autonomous-slice", "official", "stage-2", "core", "## Core Slice\nAlways keep slices small.")
	writeSkill("rn-foundation-standard", "draft", "stage-2", "stack:rn", "## RN Rules\nRespect native boundary.")
	writeSkill("setup-go-guardrails", "draft", "stage-2", "stack:go", "## Go Guardrails\nUse depguard.")
	writeSkill("eval-release-pr-gate", "official", "stage-3-a", "core", "## Release Gate\n100% hard pass.")
	writeSkill("eval-senior-quality-gate", "official", "stage-3-b", "core", "## Senior Gate\nCritical fails.")

	refDir := filepath.Join(skillsDir, "setup-go-guardrails", "references")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "lint.md"), []byte("# Go Lint Rules\nDetails here."), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	svc := NewLocalService(Options{
		SkillsDir:      skillsDir,
		CentralRepoDir: central,
		DefaultChannel: "dev",
		Store:          st,
	})
	return svc, st, workspace
}

func TestDeliver_AutoResolvesProjectProfileAndLogsDelivery(t *testing.T) {
	svc, st, workspace := setupTestEnv(t)
	ctx := context.Background()

	projDir := filepath.Join(workspace, "my-rn-app")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	projYAML := "project_id: my-rn-app\nrepo_lock_key: my-rn-app\nprofile:\n  channel: dev\n  service_type: mobile-app\n  stacks: [rn]\ncommands:\n  static_check: \"echo lint-ok\"\n  test: \"echo test-ok\"\n"
	if err := os.WriteFile(filepath.Join(projDir, "rd-project.yaml"), []byte(projYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	bundle, err := svc.Deliver(ctx, DeliverInput{
		Domain:  "dev",
		Project: "my-rn-app",
		Caller:  "test-cli",
	})
	if err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}
	if bundle.Channel != skillset.ChannelDev {
		t.Fatalf("expected channel=dev, got %q", bundle.Channel)
	}
	if len(bundle.SkillsApplied) != 2 {
		t.Fatalf("expected 2 skills (core + rn), got %+v", bundle.SkillsApplied)
	}

	logs, err := st.ListDeliveryLogs(ctx, "my-rn-app", 10)
	if err != nil {
		t.Fatalf("ListDeliveryLogs failed: %v", err)
	}
	if len(logs) != 1 || logs[0].BundleID != bundle.BundleID || logs[0].Caller != "test-cli" {
		t.Fatalf("unexpected delivery logs: %+v", logs)
	}

	// Explicit channel=prod overrides project profile dev channel.
	prodBundle, err := svc.Deliver(ctx, DeliverInput{
		Domain:  "dev",
		Project: "my-rn-app",
		Channel: "prod",
	})
	if err != nil {
		t.Fatalf("Deliver prod failed: %v", err)
	}
	if len(prodBundle.SkillsApplied) != 1 || prodBundle.SkillsApplied[0].Name != "impl-autonomous-slice" {
		t.Fatalf("expected only official core skill under prod channel, got %+v", prodBundle.SkillsApplied)
	}
}

func TestVerify_RunsDeterministicChecksAndEnforcesBoundary(t *testing.T) {
	svc, _, workspace := setupTestEnv(t)
	ctx := context.Background()

	projDir := filepath.Join(workspace, "my-go-app")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	projYAML := "project_id: my-go-app\nrepo_lock_key: my-go-app\nprofile:\n  stacks: [go]\ncommands:\n  static_check: \"echo static-ok\"\n  test: \"echo test-ok\"\n"
	if err := os.WriteFile(filepath.Join(projDir, "rd-project.yaml"), []byte(projYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Verify(ctx, VerifyInput{
		ProjectPath: projDir,
		Mode:        "fast",
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed || res.Checks == nil || !res.Checks.AllPassed {
		t.Fatalf("expected Verify to pass, got %+v", res)
	}
	if res.Bundle == nil || len(res.Bundle.SkillsApplied) == 0 {
		t.Fatalf("expected Stage 3 verification bundle included, got %+v", res.Bundle)
	}

	// Security boundary: path outside allowed workspace must be rejected.
	outsideDir := t.TempDir()
	_, err = svc.Verify(ctx, VerifyInput{ProjectPath: outsideDir})
	if !errors.Is(err, ErrProjectOutsideAllowed) {
		t.Fatalf("expected ErrProjectOutsideAllowed for outside path, got %v", err)
	}
}

// VR-08: ReportFeedback writes only to SQLite inbox, deduplicates open reports, and never modifies skills/.
func TestReportFeedback_VR08_IsolatedInboxAndDeduplication(t *testing.T) {
	svc, _, workspace := setupTestEnv(t)
	ctx := context.Background()

	skillsDir := filepath.Join(workspace, "dev-automation", "skills")
	beforeEntries, err := os.ReadDir(skillsDir)
	if err != nil {
		t.Fatal(err)
	}

	out1, err := svc.ReportFeedback(ctx, FeedbackInput{
		SourceProject: "app-factory",
		BundleID:      "bnd_test_1",
		Domain:        "dev",
		Category:      "skill_gap",
		Symptom:       "Missing FlatList memoization rule caused scroll jank",
		Evidence:      "frame drop 60->24fps on Android",
		Proposal:      "Add FlatList getItemLayout guidance to rn-foundation-standard",
	})
	if err != nil {
		t.Fatalf("ReportFeedback 1 failed: %v", err)
	}
	if out1.Duplicate {
		t.Fatal("expected first report not to be duplicate")
	}
	if out1.Report.Status != string(store.FeedbackReceived) {
		t.Fatalf("expected RECEIVED status, got %s", out1.Report.Status)
	}
	if !strings.Contains(out1.DraftMarkdown, "Missing FlatList memoization rule") {
		t.Fatalf("expected DraftMarkdown to include symptom, got %s", out1.DraftMarkdown)
	}

	// Second identical submission deduplicates cleanly.
	out2, err := svc.ReportFeedback(ctx, FeedbackInput{
		SourceProject: "app-factory",
		Domain:        "dev",
		Category:      "skill_gap",
		Symptom:       "  missing   FlatList memoization rule caused scroll jank ",
	})
	if err != nil {
		t.Fatalf("ReportFeedback 2 failed: %v", err)
	}
	if !out2.Duplicate || out2.Report.ID != out1.Report.ID {
		t.Fatalf("expected duplicate pointing to %s, got dup=%v id=%s", out1.Report.ID, out2.Duplicate, out2.Report.ID)
	}

	list, err := svc.ListFeedback(ctx, "RECEIVED", 10)
	if err != nil {
		t.Fatalf("ListFeedback failed: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 deduplicated feedback report, got %d", len(list))
	}

	afterEntries, err := os.ReadDir(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(beforeEntries) != len(afterEntries) {
		t.Fatalf("skills/ directory was unexpectedly modified: before=%d after=%d", len(beforeEntries), len(afterEntries))
	}
}

type stubDispatcher struct {
	dispatched []IntakeItem
}

func (d *stubDispatcher) DispatchIntake(_ context.Context, item IntakeItem) (string, error) {
	d.dispatched = append(d.dispatched, item)
	return "TASK-AUTO-1", nil
}

func TestNarrowDoors_GuideSubmitReadReportAndTriage(t *testing.T) {
	svc, _, workspace := setupTestEnv(t)
	disp := &stubDispatcher{}
	svc.SetDispatcher(disp)
	ctx := context.Background()

	// Add a design skill so auto-routing to design can be verified.
	designDir := filepath.Join(workspace, "dev-automation", "skills", "design-data-model")
	if err := os.MkdirAll(designDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(designDir, "SKILL.md"), []byte("---\nname: design-data-model\ndescription: Data model\nmetadata:\n  status: official\n  version: \"1.0\"\n  stages: [stage-1]\n  scopes: [core]\n---\n## Schema\nDefine RLS."), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1) Guide auto-routes design vs dev vs verify from intent.
	gDesign, err := svc.Guide(ctx, GuideInput{Intent: "DB 스키마 설계와 아키텍처 검토"})
	if err != nil || gDesign.RoutedDomain != "design" {
		t.Fatalf("expected auto-route to design, got domain=%q err=%v", gDesign.RoutedDomain, err)
	}
	gDev, err := svc.Guide(ctx, GuideInput{Intent: "리스트 컴포넌트 구현", Stacks: []string{"rn"}})
	if err != nil || gDev.RoutedDomain != "dev" || len(gDev.Bundle.SkillsApplied) < 2 {
		t.Fatalf("expected auto-route to dev with rn stack, got domain=%q skills=%+v err=%v", gDev.RoutedDomain, gDev.Bundle.SkillsApplied, err)
	}

	// 2) Submit auto-routes task to internal AutomationDispatcher.
	subOut, err := svc.Submit(ctx, SubmitInput{
		SourceProject: "app-automation",
		Title:         "Add offline retry backoff",
		Body:          "Queue task for mobile sync",
	})
	if err != nil || subOut.Item.RoutedPipeline != "orchestrator-queue" || subOut.DispatchedTaskID != "TASK-AUTO-1" {
		t.Fatalf("unexpected submit outcome: err=%v out=%+v", err, subOut)
	}

	// 3) Report auto-classifies CLI UX friction & supports periodic triage (accept -> dispatches task, drop -> DROPPED).
	repCLI, err := svc.Report(ctx, ReportInput{
		Message:       "rd-harness guide 플래그 이름이 헷갈리고 불편함",
		CommandOrTool: "rd-harness guide",
		SourceProject: "app-automation",
	})
	if err != nil {
		t.Fatalf("Report CLI failed: %v", err)
	}
	if repCLI.Report.Target != "cli" || repCLI.Report.Category != "ux_friction" {
		t.Fatalf("expected auto-classified target=cli category=ux_friction, got target=%q cat=%q", repCLI.Report.Target, repCLI.Report.Category)
	}

	// Read door inspects reports & intakes.
	readRep, err := svc.Read(ctx, ReadInput{Kind: "report", Target: "cli", Status: "OPEN"})
	if err != nil || len(readRep.Reports) != 1 {
		t.Fatalf("expected 1 open cli report, got err=%v reports=%+v", err, readRep.Reports)
	}
	readIn, err := svc.Read(ctx, ReadInput{Kind: "intake", Project: "app-automation"})
	if err != nil || len(readIn.Intakes) != 1 {
		t.Fatalf("expected 1 intake item, got err=%v intakes=%+v", err, readIn.Intakes)
	}

	// Triage accept dispatches an improvement task.
	triAccept, err := svc.TriageReport(ctx, TriageInput{
		ID:       repCLI.Report.ID,
		Decision: "accept",
		Note:     "Will simplify flag aliases",
	})
	if err != nil || triAccept.Report.Status != string(store.FeedbackAccepted) || triAccept.DispatchedTaskID == "" {
		t.Fatalf("expected ACCEPTED + dispatched task, got err=%v out=%+v", err, triAccept)
	}

	// Second report can be dropped cleanly.
	repDrop, err := svc.Report(ctx, ReportInput{Message: "minor typo idea"})
	if err != nil {
		t.Fatal(err)
	}
	triDrop, err := svc.TriageReport(ctx, TriageInput{
		ID:       repDrop.Report.ID,
		Decision: "drop",
		Note:     "Not actionable",
	})
	if err != nil || triDrop.Report.Status != string(store.FeedbackDropped) {
		t.Fatalf("expected DROPPED, got err=%v out=%+v", err, triDrop)
	}
}
