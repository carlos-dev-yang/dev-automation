package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// T01: transport retries share identity, but different payloads must not overwrite a Run.
func TestDurableIntakePreservesRequestAndRejectsConflictingReplay(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	store, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	registerProject(t, store, "carlos", "project", "repo")
	svc := kernel.New(store)
	req := domain.IntakeRequest{Actor: "carlos", Source: "chat:account/channel", ExternalKey: "message-42", ProjectID: "project", RepoID: "repo", Text: "한국어 원문", Payload: "{\"task\":\"inspect\"}", Attachments: []domain.Attachment{{Ref: "asset://x", Hash: "sha256:x"}}, Goal: domain.GoalAnswer}
	const callers = 8
	ids := make(chan domain.RunID, callers)
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Go(func() { r, err := svc.Submit(ctx, req); ids <- r.ID; errs <- err })
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var id domain.RunID
	for got := range ids {
		if id != "" && id != got {
			t.Fatal("duplicate Run")
		}
		id = got
	}
	req.Text = "changed"
	if _, err := svc.Submit(ctx, req); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("replay conflict lost: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	run, err := store.ReadRun(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if run.Request.Text != "한국어 원문" || run.Request.Payload != req.Payload || len(run.Request.Attachments) != 1 || run.Status != domain.RunPlanning {
		t.Fatalf("request/state not durable: %+v", run)
	}
	events, err := store.Events(ctx, id, 0)
	if err != nil || len(events) != 1 {
		t.Fatalf("duplicate or missing intake event: %v %v", events, err)
	}
}

// An aborted transaction must not leave an event or a half-created Run.
func TestTransactionRollbackLeavesNoPartialIntake(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	failure := errors.New("injected failure")
	err = store.Transact(ctx, func(tx ports.StateTx) error {
		if err := tx.InsertRun(ctx, domain.Run{ID: "r", Status: domain.RunPlanning, Version: 1, PlanRevision: 1, Request: domain.IntakeRequest{Actor: "a", Source: "s", ExternalKey: "k", ProjectID: "p", RepoID: "repo", Text: "t", Goal: domain.GoalAnswer}, InputHash: "h"}); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := store.ReadRun(ctx, "r"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("rollback left Run: %v", err)
	}
}
