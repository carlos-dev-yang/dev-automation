package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestCleanupRetryGrantsBoundedCapacityWithoutErasingFailureHistory(t *testing.T) {
	for _, outcome := range []string{"started", "unknown"} {
		t.Run(outcome, func(t *testing.T) { cleanupRetryScenario(t, outcome) })
	}
}
func cleanupRetryScenario(t *testing.T, outcome string) {
	t.Helper()
	state, fs, run := terminalRuntime(t, outcome)
	ctx := context.Background()
	now := time.Now()
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }))
	cleaner := &runtimeCleaner{failure: errors.New("temporary removal failure")}
	driver := kernel.NewFinalizationDriver(svc, cleaner)
	for range 2 {
		if _, err := driver.Advance(ctx, run.ID); err == nil {
			t.Fatal("failure hidden")
		}
		now = now.Add(2 * time.Second)
	}
	now = now.Add(6 * time.Minute)
	blocked, err := driver.Advance(ctx, run.ID)
	if err != nil || blocked.Status != "blocked" || cleaner.calls != 2 {
		t.Fatal(blocked, err, cleaner)
	}
	command := domain.CleanupRetryCommand{CommandID: "cleanup-retry-one", ExpectedFinalizationVersion: blocked.Version, Reason: "storage repaired; retry owned resources"}
	apiService := api.NewManaged(svc, nil)
	request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, CleanupRetry: &command}
	if _, err := apiService.Control(ctx, "retry_cleanup", request, api.Principal{AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := svc.RetryFinalization(ctx, run.ID, "foreign", command); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if outcome == "unknown" {
		attemptsBefore, err := state.Attempts(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		unavailable := testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: attemptsBefore[0].OutputRef}), kernel.WithClock(func() time.Time { return now }))
		if _, err := unavailable.RetryFinalization(ctx, run.ID, "owner", command); !errors.Is(err, domain.ErrEvidenceUnavailable) {
			t.Fatal("unverified collected evidence authorized retry", err)
		}

	}
	response, err := apiService.Control(ctx, "retry_cleanup", request, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	receipt := response.(domain.CleanupRetryRecord)
	recovered := testService(state, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }))
	repeated, err := recovered.RetryFinalization(ctx, run.ID, "owner", command)
	if err != nil || repeated.Command.CommandID != receipt.Command.CommandID || repeated.FinalizationVersion != receipt.FinalizationVersion {
		t.Fatal("replay changed retry grant", repeated, err)
	}
	resources, _ := state.Resources(ctx, run.ID)
	var child domain.Effect
	readChild := func() {
		t.Helper()
		if err := state.Transact(ctx, func(tx ports.StateTx) error {
			var e error
			child, e = tx.ReadEffectByKey(ctx, "cleanup_runtime:"+resources[0].ID)
			return e
		}); err != nil {
			t.Fatal(err)
		}
	}
	readChild()
	if child.ExecutionTries != 2 || child.CleanupTryLimit != 4 {
		t.Fatal("retry reset history", child)
	}
	driver = kernel.NewFinalizationDriver(recovered, cleaner)
	for range 2 {
		if _, err := driver.Advance(ctx, run.ID); err == nil {
			t.Fatal("retry failure hidden")
		}
		now = now.Add(2 * time.Second)
	}
	blocked, err = driver.Advance(ctx, run.ID)
	if err != nil || blocked.Status != "blocked" || cleaner.calls != 4 {
		t.Fatal("unbounded explicit retry", blocked, cleaner, err)
	}
	readChild()
	if child.ExecutionTries != 4 || child.CleanupTryLimit != 4 {
		t.Fatal(child)
	}
	if _, err := recovered.RetryFinalization(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Advance(ctx, run.ID); err != nil || cleaner.calls != 4 {
		t.Fatal("old receipt renewed retries", cleaner, err)
	}
	stale := command
	stale.CommandID = "stale"
	if _, err := recovered.RetryFinalization(ctx, run.ID, "owner", stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	command.CommandID = "cleanup-retry-two"
	command.ExpectedFinalizationVersion = blocked.Version
	cleaner.failure = nil
	if _, err := recovered.RetryFinalization(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	complete, err := driver.Advance(ctx, run.ID)
	if err != nil || complete.Status != "complete" || cleaner.calls != 5 {
		t.Fatal(complete, cleaner, err)
	}
	readChild()
	if child.ExecutionTries != 5 || child.CleanupTryLimit != 6 {
		t.Fatal(child)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	if current.Status != domain.RunCancelled || current.Version != run.Version || len(attempts) != 1 || complete.EffectID != blocked.EffectID {
		t.Fatal("cleanup renewed Run or execution", current, attempts, complete)
	}
}

func TestCleanupRetryCannotReissueAnUnknownRemoval(t *testing.T) {
	state, fs, run := terminalRuntime(t)
	ctx := context.Background()
	now := time.Now()
	wrapped := &rejectCleanupResult{StateStore: state, reject: true}
	svc := testService(wrapped, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }))
	cleaner := &runtimeCleaner{}
	driver := kernel.NewFinalizationDriver(svc, cleaner)
	if _, err := driver.Advance(ctx, run.ID); err == nil {
		t.Fatal("lost commit hidden")
	}
	now = now.Add(6 * time.Minute)
	blocked, err := driver.Advance(ctx, run.ID)
	if err != nil || blocked.Status != "blocked" {
		t.Fatal(blocked, err)
	}
	_, err = svc.RetryFinalization(ctx, run.ID, "owner", domain.CleanupRetryCommand{CommandID: "must-observe", ExpectedFinalizationVersion: blocked.Version, Reason: "cannot replace observation with retry"})
	if !errors.Is(err, domain.ErrConflict) || cleaner.calls != 1 {
		t.Fatal("unknown cleanup reissued", err, cleaner)
	}
}

type rejectCleanupEvidence struct {
	ports.EvidenceStore
	id string
}

func (e rejectCleanupEvidence) Verify(ctx context.Context, ref domain.ArtifactRef) error {
	if ref.ID == e.id {
		return domain.ErrEvidenceUnavailable
	}
	return e.EvidenceStore.Verify(ctx, ref)
}
