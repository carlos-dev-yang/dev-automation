package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestRunWorktreeCannotBeBorrowedByAnotherRun(t *testing.T) {
	store, svc, first := plannedRun(t)
	ctx := context.Background()
	second, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "two", ProjectID: "p", RepoID: "r", Text: "different change", Goal: domain.GoalValidated})
	if err != nil {
		t.Fatal(err)
	}
	var plan domain.PlanRecord
	if err := store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		plan, err = tx.ReadPlan(ctx, first.ID, first.PlanRevision)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlan(ctx, second.ID, "owner", second.Version, plan.Plan); err != nil {
		t.Fatal(err)
	}
	ids, err := store.FindActionCandidates(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		var step domain.Step
		if err := store.Transact(ctx, func(tx ports.StateTx) error { var err error; step, err = tx.ReadStep(ctx, id); return err }); err != nil {
			t.Fatal(err)
		}
		if step.RunID == second.ID {
			if _, err := svc.Claim(ctx, id); !errors.Is(err, domain.ErrUnauthorized) {
				t.Fatalf("other Run borrowed first worktree: %v", err)
			}
		}
	}
}
func TestWorkspaceCreationIntentSurvivesCancelAndLateObservation(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	project, err := store.ReadProject(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.WorktreeSpec{RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: filepath.Join(project.WorkspaceRoot, "trees", string(run.ID)), BaseOID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Branch: "refs/heads/codex/" + string(run.ID), OwnerToken: "owned-operation-token"}
	intent, err := svc.PrepareWorktree(ctx, run.ID, "owner", spec)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.PrepareWorktree(ctx, run.ID, "owner", spec)
	if err != nil || again.EffectID != intent.EffectID {
		t.Fatalf("duplicate creation: %+v %v", again, err)
	}
	before, err := store.ReadResource(ctx, intent.ID)
	if err != nil || before.State != "planned" {
		t.Fatalf("creation not durable before I/O: %+v %v", before, err)
	}
	if _, err := svc.BeginWorkspacePreparation(ctx, intent.EffectID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordWorkspaceUnknown(ctx, intent.EffectID); err != nil {
		t.Fatal(err)
	}
	unknown, err := store.ReadResource(ctx, intent.ID)
	if err != nil || unknown.State != "unknown" {
		t.Fatalf("partial creation forgotten: %+v %v", unknown, err)
	}
	restarted := testService(store)
	if err := restarted.RecordWorkspacePrepared(ctx, intent.EffectID, spec); err != nil {
		t.Fatal(err)
	}
	kept, err := store.ReadResource(ctx, intent.ID)
	if err != nil || kept.State != "present" || kept.OwnerRunID != run.ID {
		t.Fatalf("late created resource lost: %+v %v", kept, err)
	}
	current, err := store.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunStopping {
		t.Fatalf("cancelled Run reactivated: %+v %v", current, err)
	}
	if _, err := restarted.BeginWorkspacePreparation(ctx, intent.EffectID); err == nil {
		t.Fatal("completed creation replayed")
	}
}

type uncertainWorkspace struct {
	calls     int
	confirmed bool
}

func (p *uncertainWorkspace) Create(context.Context, domain.Resource) (domain.WorktreeSpec, error) {
	p.calls++
	return domain.WorktreeSpec{}, errors.New("lost result after creation")
}
func (p *uncertainWorkspace) ObserveCreated(_ context.Context, r domain.Resource) (domain.WorktreeSpec, error) {
	if !p.confirmed {
		return domain.WorktreeSpec{}, domain.ErrConflict
	}
	return r.Worktree, nil
}
func TestWorkspaceDriverObservesUnknownWithoutRepeatingCreation(t *testing.T) {
	store, svc, run := plannedRun(t)
	ctx := context.Background()
	project, err := store.ReadProject(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.WorktreeSpec{RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: filepath.Join(project.WorkspaceRoot, "trees", string(run.ID)), BaseOID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Branch: "refs/heads/codex/" + string(run.ID), OwnerToken: "owned"}
	r, err := svc.PrepareWorktree(ctx, run.ID, "owner", spec)
	if err != nil {
		t.Fatal(err)
	}
	provider := &uncertainWorkspace{}
	driver := kernel.NewWorkspaceDriver(svc, provider)
	if err := driver.PrepareEffect(ctx, r.EffectID); err == nil {
		t.Fatal("unknown creation hidden")
	}
	driver = kernel.NewWorkspaceDriver(testService(store), provider)
	if err := driver.RecoverEffect(ctx, r.EffectID); err == nil {
		t.Fatal("unconfirmed recovery succeeded")
	}
	provider.confirmed = true
	if err := driver.RecoverEffect(ctx, r.EffectID); err != nil {
		t.Fatal(err)
	}
	after, err := store.ReadResource(ctx, r.ID)
	if err != nil || after.State != "present" || provider.calls != 1 {
		t.Fatalf("spawned again or lost ownership: %+v calls=%d err=%v", after, provider.calls, err)
	}
}
