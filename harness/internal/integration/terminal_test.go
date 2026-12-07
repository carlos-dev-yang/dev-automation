package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"testing"
)

// T23: terminal and cleanup intent commit together; failed evidence storage cannot produce terminal.
func TestCancelTerminalRequiresEvidenceAndCreatesOneFinalization(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("terminal without evidence store")
	}
	r, _ := store.ReadRun(ctx, run.ID)
	if r.Status != domain.RunStopping {
		t.Fatal("failed terminal write advanced run")
	}
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	failing := kernel.New(rejectFinalizationStore{StateStore: store}, kernel.WithEvidence(fs))
	if _, err := failing.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("DB failure ignored")
	}
	r, _ = store.ReadRun(ctx, run.ID)
	if r.Status != domain.RunStopping {
		t.Fatal("partial terminal committed")
	}
	if _, err := store.ReadFinalization(ctx, run.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("partial finalization committed")
	}
	svc = kernel.New(store, kernel.WithEvidence(fs))
	done, err := svc.FinishRun(ctx, run.ID)
	if err != nil || done.Status != domain.RunCancelled {
		t.Fatalf("cancel: %+v %v", done, err)
	}
	f, err := store.ReadFinalization(ctx, run.ID)
	if err != nil || f.Status != "pending" || !f.Manifest.Valid() {
		t.Fatalf("terminal lost cleanup: %+v %v", f, err)
	}
}

type rejectFinalizationStore struct{ ports.StateStore }

func (s rejectFinalizationStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectFinalizationTx{StateTx: tx}) })
}

type rejectFinalizationTx struct{ ports.StateTx }

func (rejectFinalizationTx) InsertFinalization(context.Context, domain.Finalization) error {
	return errors.New("injected finalization DB failure")
}
