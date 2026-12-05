package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

func TestIntakeDispatcherAndChatReportsTriage(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = t.TempDir()
	eng := NewEngine(cfg, st, executor.NewRegistry(), nil)
	ctx := context.Background()

	// 1) IntakeDispatcher enqueues external submit directly into SQLite orchestrator_tasks.
	disp := NewIntakeDispatcher(st)
	taskID, err := disp.DispatchIntake(ctx, capability.IntakeItem{
		ID:             "in_20261202_abc1",
		SourceProject:  "app-automation",
		Kind:           "task",
		RoutedPipeline: "orchestrator-queue",
		Title:          "Improve CLI flag ergonomics",
	})
	if err != nil || taskID == "" {
		t.Fatalf("DispatchIntake failed: err=%v taskID=%q", err, taskID)
	}
	queued, err := st.ListOrchestratorTasks(ctx, intakeBacklogScopeKey)
	if err != nil || len(queued) != 1 || queued[0].TaskID != taskID {
		t.Fatalf("expected dispatched task in intake:global queue, got err=%v tasks=%+v", err, queued)
	}

	// 2) External report filed via capability.LocalService can be reviewed, accepted, and dropped via /reports chat command.
	capSvc := capability.NewLocalService(capability.Options{
		Store:      st,
		Dispatcher: disp,
	})
	rep1, err := capSvc.Report(ctx, capability.ReportInput{
		Message:       "rd-harness guide JSON output is verbose",
		CommandOrTool: "rd-harness guide",
		SourceProject: "app-automation",
	})
	if err != nil {
		t.Fatal(err)
	}
	rep2, err := capSvc.Report(ctx, capability.ReportInput{
		Message: "Minor typo in help text",
	})
	if err != nil {
		t.Fatal(err)
	}

	listMsg, err := eng.HandleMessage(ctx, IncomingMessage{Channel: "local", ChatID: "ops-1", UserID: "u1", Text: "/reports"})
	if err != nil || !strings.Contains(listMsg.Text, rep1.Report.ID) || !strings.Contains(listMsg.Text, rep2.Report.ID) {
		t.Fatalf("expected /reports to list both open reports, got err=%v text=%s", err, listMsg.Text)
	}

	acceptMsg, err := eng.HandleMessage(ctx, IncomingMessage{Channel: "local", ChatID: "ops-1", UserID: "u1", Text: "/reports accept " + rep1.Report.ID + " add --compact flag"})
	if err != nil || !strings.Contains(acceptMsg.Text, "Accepted report") {
		t.Fatalf("expected /reports accept to succeed, got err=%v text=%s", err, acceptMsg.Text)
	}
	chatTasks, err := st.ListOrchestratorTasks(ctx, "chat:local:ops-1")
	if err != nil || len(chatTasks) != 1 || chatTasks[0].TargetNode != "dev-automation" {
		t.Fatalf("expected accepted report queued into chat orchestrator_tasks, got err=%v tasks=%+v", err, chatTasks)
	}

	dropMsg, err := eng.HandleMessage(ctx, IncomingMessage{Channel: "local", ChatID: "ops-1", UserID: "u1", Text: "/reports drop " + rep2.Report.ID + " wontfix"})
	if err != nil || !strings.Contains(dropMsg.Text, "Dropped report") {
		t.Fatalf("expected /reports drop to succeed, got err=%v text=%s", err, dropMsg.Text)
	}

	afterList, err := eng.HandleMessage(ctx, IncomingMessage{Channel: "local", ChatID: "ops-1", UserID: "u1", Text: "/reports list cli"})
	if err != nil || !strings.Contains(afterList.Text, rep1.Report.ID) || strings.Contains(afterList.Text, rep2.Report.ID) {
		t.Fatalf("expected dropped report excluded from open list, got err=%v text=%s", err, afterList.Text)
	}
}
