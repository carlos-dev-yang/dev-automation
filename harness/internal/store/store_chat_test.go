package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"unicode/utf8"
)

// Verifies VR-1 & VR-3: Chat messages (Korean/emoji) and orchestrator task queue persist across DB reopen
// and ListRecentChatMessages returns exact chronological sliding window of size N.
func TestChatMessagesAndQueuePersistAcrossReopenAndSliceUTF8(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "state.db")

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// Write 25 Korean + emoji turns
	for i := 1; i <= 25; i++ {
		role := "user"
		if i%2 == 0 {
			role = "assistant"
		}
		content := fmt.Sprintf("턴-%02d: 한글테스트🔥 우선순위 작업 확인", i)
		if _, err := s.AppendChatMessage(ctx, ChatMessage{
			Channel: "telegram",
			ChatID:  "hub-1",
			UserID:  "tg:1",
			Role:    role,
			Content: content,
		}); err != nil {
			t.Fatalf("AppendChatMessage %d failed: %v", i, err)
		}
	}

	if err := s.UpsertOrchestratorTasks(ctx, "chat:telegram:hub-1", []OrchestratorTask{
		{TaskID: "T-2", Title: "두번째 작업", Priority: 2, Order: 2, Status: "PENDING", DependsOn: []string{"T-1"}},
		{TaskID: "T-1", Title: "첫번째 작업", Priority: 1, Order: 1, Status: "IN_PROGRESS", Skills: []string{"setup-go-guardrails"}},
	}); err != nil {
		t.Fatalf("UpsertOrchestratorTasks failed: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Reopen DB to prove full persistence (VR-1)
	s2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer s2.Close()

	recent, err := s2.ListRecentChatMessages(ctx, "telegram", "hub-1", 10)
	if err != nil {
		t.Fatalf("ListRecentChatMessages failed: %v", err)
	}
	if len(recent) != 10 {
		t.Fatalf("expected sliding window of 10 messages, got %d", len(recent))
	}
	// Chronological order: 16..25
	for idx, m := range recent {
		want := fmt.Sprintf("턴-%02d: 한글테스트🔥 우선순위 작업 확인", 16+idx)
		if !utf8.ValidString(m.Content) || m.Content != want {
			t.Fatalf("VR-3 violation at idx %d: got %q, want %q", idx, m.Content, want)
		}
	}

	tasks, err := s2.ListOrchestratorTasks(ctx, "chat:telegram:hub-1")
	if err != nil {
		t.Fatalf("ListOrchestratorTasks failed: %v", err)
	}
	if len(tasks) != 2 || tasks[0].TaskID != "T-1" || tasks[1].TaskID != "T-2" {
		t.Fatalf("VR-1 violation: unexpected persisted tasks: %+v", tasks)
	}
	if len(tasks[1].DependsOn) != 1 || tasks[1].DependsOn[0] != "T-1" {
		t.Fatalf("expected DependsOn=[T-1], got %+v", tasks[1].DependsOn)
	}
}

// Verifies VR-5: Concurrent chat message writes and task queue upserts across 5 goroutines succeed with 0 races/data loss.
func TestConcurrentChatMessagesAndQueueWrites(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "race.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	const workers = 5
	const perWorker = 8
	start := make(chan struct{})
	errCh := make(chan error, workers*perWorker*2)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			<-start
			for i := 0; i < perWorker; i++ {
				if _, err := s.AppendChatMessage(ctx, ChatMessage{
					Channel: "http",
					ChatID:  "concurrent-room",
					UserID:  fmt.Sprintf("u-%d", workerID),
					Role:    "user",
					Content: fmt.Sprintf("worker-%d-msg-%d", workerID, i),
				}); err != nil {
					errCh <- err
				}
				taskID := fmt.Sprintf("W%d-T%d", workerID, i)
				if err := s.UpsertOrchestratorTasks(ctx, "chat:http:concurrent-room", []OrchestratorTask{
					{TaskID: taskID, Title: taskID, Priority: 2, Order: workerID*10 + i + 1, Status: "PENDING"},
				}); err != nil {
					errCh <- err
				}
			}
		}(w)
	}
	close(start)
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("VR-5 violation: concurrent write failed: %v", err)
	}

	msgs, err := s.ListRecentChatMessages(ctx, "http", "concurrent-room", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != workers*perWorker {
		t.Fatalf("VR-5 violation: expected %d messages, got %d", workers*perWorker, len(msgs))
	}

	tasks, err := s.ListOrchestratorTasks(ctx, "chat:http:concurrent-room")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != workers*perWorker {
		t.Fatalf("VR-5 violation: expected %d tasks, got %d", workers*perWorker, len(tasks))
	}
}

// Verifies VR-7 (B-08): Scoped chat sessions keep /chat and /ask sessions completely isolated in the same room.
func TestScopedChatSessionsIsolationAndActiveRunSummaries(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "sessions.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.UpsertScopedChatSession(ctx, "telegram", "room-1", "chat", "codex", "sess-chat-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertScopedChatSession(ctx, "telegram", "room-1", "ask", "gemini", "sess-ask-1"); err != nil {
		t.Fatal(err)
	}

	chatAdapter, chatSID, err := s.GetScopedChatSession(ctx, "telegram", "room-1", "chat")
	if err != nil || chatAdapter != "codex" || chatSID != "sess-chat-1" {
		t.Fatalf("VR-7 violation: chat session corrupted by ask: (%q, %q, %v)", chatAdapter, chatSID, err)
	}
	askAdapter, askSID, err := s.GetScopedChatSession(ctx, "telegram", "room-1", "ask")
	if err != nil || askAdapter != "gemini" || askSID != "sess-ask-1" {
		t.Fatalf("VR-7 violation: ask session mismatch: (%q, %q, %v)", askAdapter, askSID, err)
	}

	if err := s.DeleteScopedChatSessions(ctx, "telegram", "room-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetScopedChatSession(ctx, "telegram", "room-1", "chat"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after DeleteScopedChatSessions, got %v", err)
	}

	// Active run summary cards exclude COMPLETED and CANCELLED runs.
	p, err := s.UpsertProject(ctx, Project{ID: "p1", Name: "app-automation", RootPath: "/tmp/app-automation", RepoLockKey: "app-automation"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.CreateRun(ctx, Run{ID: "r-active", ProjectID: p.ID, Title: "Active work", State: StateImplementing})
	_, _ = s.CreateRun(ctx, Run{ID: "r-done", ProjectID: p.ID, Title: "Done work", State: StateCompleted})
	_, _ = s.CreateRun(ctx, Run{ID: "r-cancel", ProjectID: p.ID, Title: "Cancelled work", State: StateCancelled})

	summaries, err := s.ListActiveRunSummaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].RunID != "r-active" || summaries[0].ProjectName != "app-automation" {
		t.Fatalf("unexpected active run summaries: %+v", summaries)
	}
}

// Verifies VR-2 & VR-4: Atomic ClaimOrchestratorTask permits exactly 1 winner under 5-goroutine contention,
// and RecoverOrphanedQueueTasks moves IN_PROGRESS tasks back to BLOCKED on daemon restart.
func TestConcurrentQueueTaskAtomicClaimAndOrphanRecovery(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "claim.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.UpsertOrchestratorTasks(ctx, "chat:telegram:room-1", []OrchestratorTask{
		{TaskID: "T-RACE", Title: "Contended task", Priority: 1, Order: 1, Status: "PENDING"},
	}); err != nil {
		t.Fatal(err)
	}

	const contenders = 5
	start := make(chan struct{})
	var mu sync.Mutex
	winners := 0
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := s.ClaimOrchestratorTask(ctx, "chat:telegram:room-1", "T-RACE")
			if err != nil {
				t.Errorf("ClaimOrchestratorTask error: %v", err)
				return
			}
			if ok {
				mu.Lock()
				winners++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()

	if winners != 1 {
		t.Fatalf("VR-2 violation: expected exactly 1 atomic claim winner, got %d", winners)
	}

	// Simulate crash recovery on daemon restart (VR-4)
	recovered, err := s.RecoverOrphanedQueueTasks(ctx)
	if err != nil {
		t.Fatalf("RecoverOrphanedQueueTasks failed: %v", err)
	}
	if len(recovered) != 1 || recovered[0].TaskID != "T-RACE" || recovered[0].Status != "BLOCKED" {
		t.Fatalf("VR-4 violation: expected T-RACE recovered to BLOCKED, got %+v", recovered)
	}

	tasks, err := s.ListOrchestratorTasks(ctx, "chat:telegram:room-1")
	if err != nil || len(tasks) != 1 || tasks[0].Status != "BLOCKED" {
		t.Fatalf("VR-4 violation: DB status not updated to BLOCKED: %+v err=%v", tasks, err)
	}

	// Recovered BLOCKED task can be claimed again on retry
	reclaimed, err := s.ClaimOrchestratorTask(ctx, "chat:telegram:room-1", "T-RACE")
	if err != nil || !reclaimed {
		t.Fatalf("expected BLOCKED task to be re-claimable on /run retry, got reclaimed=%v err=%v", reclaimed, err)
	}
}

// Verifies VR-9: DeleteScopedChatSessions (/reset) advances the sliding cursor so ListRecentChatMessages
// starts fresh while preserving all historical chat_messages rows in the append-only audit log.
func TestResetAdvancesSlidingCursorWhilePreservingAuditLog(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "reset-cursor.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	_, _ = s.AppendChatMessage(ctx, ChatMessage{Channel: "telegram", ChatID: "room-r", UserID: "u1", Role: "user", Content: "old-1"})
	_, _ = s.AppendChatMessage(ctx, ChatMessage{Channel: "telegram", ChatID: "room-r", UserID: "bot", Role: "assistant", Content: "old-2"})

	if err := s.DeleteScopedChatSessions(ctx, "telegram", "room-r"); err != nil {
		t.Fatalf("DeleteScopedChatSessions failed: %v", err)
	}

	recentAfterReset, err := s.ListRecentChatMessages(ctx, "telegram", "room-r", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recentAfterReset) != 0 {
		t.Fatalf("VR-9 violation: expected 0 sliding messages immediately after /reset, got %+v", recentAfterReset)
	}

	// Audit log must still hold the 2 old rows.
	totalCount, err := s.CountAllChatMessages(ctx, "telegram", "room-r")
	if err != nil || totalCount != 2 {
		t.Fatalf("VR-9 violation: expected 2 preserved audit rows, got count=%d err=%v", totalCount, err)
	}

	// New messages after /reset appear cleanly in sliding window.
	_, _ = s.AppendChatMessage(ctx, ChatMessage{Channel: "telegram", ChatID: "room-r", UserID: "u1", Role: "user", Content: "fresh-1"})
	recentFresh, err := s.ListRecentChatMessages(ctx, "telegram", "room-r", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recentFresh) != 1 || recentFresh[0].Content != "fresh-1" {
		t.Fatalf("VR-9 violation: expected only fresh-1 after reset, got %+v", recentFresh)
	}
}
