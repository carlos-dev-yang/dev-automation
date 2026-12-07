package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

type rejectedInputs struct{ fixtureInputs }

func (rejectedInputs) Prepare(context.Context, domain.InputScope) (domain.ReadyInput, error) {
	return domain.ReadyInput{}, domain.ErrEvidenceUnavailable
}
func (rejectedInputs) Verify(context.Context, domain.ArtifactRef) error {
	return domain.ErrEvidenceUnavailable
}
func TestInputPreparationFailureCannotAllocateExecutionOrBudget(t *testing.T) {
	store, _, run := plannedRun(t)
	ctx := context.Background()
	svc := kernel.New(store, kernel.WithExecutionInputs(rejectedInputs{}))
	ids, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, ids[0]); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatalf("input failure bypassed: %v", err)
	}
	attempts, err := store.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 0 {
		t.Fatal("input failure allocated attempt")
	}
	budget, err := store.ReadBudget(ctx, run.ID)
	if err != nil || budget.Reserved != 0 || budget.Spent != 0 {
		t.Fatalf("input failure spent authority: %+v %v", budget, err)
	}
	if _, err := kernel.New(store).Claim(ctx, ids[0]); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatalf("unconfigured inputs opened runtime: %v", err)
	}
}

type cancellingInputs struct {
	fixtureInputs
	service *kernel.Service
}

func (p cancellingInputs) Prepare(ctx context.Context, scope domain.InputScope) (domain.ReadyInput, error) {
	if err := p.service.Cancel(ctx, scope.Run.ID, "owner"); err != nil {
		return domain.ReadyInput{}, err
	}
	return p.fixtureInputs.Prepare(ctx, scope)
}
func TestCancellationDuringInputPreparationCannotAllocate(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	ids, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	claiming := kernel.New(store, kernel.WithExecutionInputs(cancellingInputs{service: svc}))
	if _, err := claiming.Claim(ctx, ids[0]); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale input allocated: %v", err)
	}
	attempts, err := store.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 0 {
		t.Fatal("cancelled input allocated execution")
	}
	budget, err := store.ReadBudget(ctx, run.ID)
	if err != nil || budget.Reserved != 0 {
		t.Fatalf("cancelled input reserved budget: %+v %v", budget, err)
	}
}

type roleDeadlineInputs struct{ fixtureInputs }

func (p roleDeadlineInputs) Prepare(ctx context.Context, scope domain.InputScope) (domain.ReadyInput, error) {
	prepared, err := p.fixtureInputs.Prepare(ctx, scope)
	if scope.Role == "a" {
		prepared.TimeoutMillis = 30000
	}
	if scope.Role == "b" {
		prepared.TimeoutMillis = 60000
	}
	return prepared, err
}
func TestEvaluatorDeadlinesFollowPreparedRoleContract(t *testing.T) {
	store, _, _ := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	now := time.UnixMilli(100000)
	svc := testService(store, kernel.WithEvidence(fs), kernel.WithClock(func() time.Time { return now }), kernel.WithExecutionInputs(roleDeadlineInputs{}))
	ids, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	ref := evidence(t, fs, "report and manifest")
	worker := finishWorker(t, store, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
	if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	allocated, err := svc.AllocateEvaluators(ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]int64{"a": 30000, "b": 60000}
	for _, a := range allocated {
		if a.Deadline-now.UnixMilli() != expected[a.Role] {
			t.Fatalf("role %s used wrong timeout: %d", a.Role, a.Deadline-now.UnixMilli())
		}
	}
}
