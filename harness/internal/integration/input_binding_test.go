package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

type rejectedInputs struct{ fixtureInputs }

func (rejectedInputs) Prepare(context.Context, domain.InputScope) (domain.ArtifactRef, error) {
	return domain.ArtifactRef{}, domain.ErrEvidenceUnavailable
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

func (p cancellingInputs) Prepare(ctx context.Context, scope domain.InputScope) (domain.ArtifactRef, error) {
	if err := p.service.Cancel(ctx, scope.Run.ID, "owner"); err != nil {
		return domain.ArtifactRef{}, err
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
