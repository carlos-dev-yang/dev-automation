package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"testing"
	"time"
)

type issuedCheckRunner struct {
	store   *sqlite.Store
	service *kernel.Service
	run     domain.RunID
	ref     domain.ArtifactRef
	calls   int
}

func (r *issuedCheckRunner) Execute(ctx context.Context, request domain.CheckExecution) (domain.CheckResult, error) {
	r.calls++
	err := r.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, domain.EffectID(request.OperationKey))
		if err != nil {
			return err
		}
		if e.State != "executing" {
			return domain.ErrUnauthorized
		}
		return nil
	})
	if err != nil {
		return domain.CheckResult{}, err
	}
	if err := r.service.Cancel(ctx, r.run, "owner"); err != nil {
		return domain.CheckResult{}, err
	}
	return domain.CheckResult{ID: request.Spec.ID, Target: request.Target, DefinitionHash: request.Spec.DefinitionHash, Verdict: domain.Pass, Output: r.ref}, nil
}
func (r *issuedCheckRunner) Recover(context.Context, domain.CheckExecution) (domain.CheckResult, error) {
	return domain.CheckResult{}, domain.ErrUnsupported
}
func TestCheckDriverIssuesBeforeIOAndRecordsAfterCancellation(t *testing.T) {
	store, svc, run, batch, ref := checkFixture(t)
	ctx := context.Background()
	runner := &issuedCheckRunner{store: store, service: svc, run: run.ID, ref: ref}
	driver := kernel.NewCheckDriver(svc, runner)
	if err := driver.Execute(ctx, batch.ID, "test"); err != nil {
		t.Fatal(err)
	}
	saved, err := store.ReadBatch(ctx, batch.ID)
	if err != nil || len(saved.CheckResults) != 1 {
		t.Fatalf("cancel lost check output: %+v %v", saved, err)
	}
	if _, err := svc.AllocateEvaluators(ctx, batch.ID); err == nil {
		t.Fatal("cancelled run advanced to evaluation")
	}
	if err := driver.Execute(ctx, batch.ID, "test"); err == nil || runner.calls != 1 {
		t.Fatal("check replayed")
	}
}

func checkFixture(t *testing.T) (*sqlite.Store, *kernel.Service, domain.Run, domain.EvaluationBatch, domain.ArtifactRef) {
	t.Helper()
	return checkFixtureWithSpecs(t, []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "trusted"}})
}
func checkFixtureWithSpecs(t *testing.T, specs []domain.CheckSpec) (*sqlite.Store, *kernel.Service, domain.Run, domain.EvaluationBatch, domain.ArtifactRef) {
	t.Helper()
	store, _, run := plannedRunWithChecks(t, specs)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	svc := testService(store, kernel.WithEvidence(fs))
	seedOwnedResource(t, store, run)
	ids, _ := store.FindActionCandidates(ctx, 10)
	ref := evidence(t, fs, "candidate/check evidence")
	worker := finishWorker(t, store, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
	if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}

	return store, svc, run, batch, ref
}

func seedOwnedResource(t *testing.T, store *sqlite.Store, run domain.Run) {
	t.Helper()
	ctx := context.Background()
	project, err := store.ReadProject(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := store.ReadWorkspace(ctx, "w")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Transact(ctx, func(tx ports.StateTx) error {
		effect := domain.Effect{ID: "fixture-workspace", RunID: run.ID, Kind: "prepare_workspace", Key: "fixture-workspace", State: "succeeded", Payload: "{}"}
		if err := tx.InsertEffect(ctx, effect); err != nil {
			return err
		}
		return tx.InsertResource(ctx, domain.Resource{ID: "workspace:" + string(run.ID), OwnerRunID: run.ID, WorkspaceID: "w", EffectID: effect.ID, Kind: "worktree", Ownership: "exclusive", CleanupPhase: "post_run", State: "present", Version: 1, Worktree: domain.WorktreeSpec{RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: workspace.Path, BaseOID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Branch: "refs/heads/codex/" + string(run.ID), OwnerToken: "fixture-owner"}})
	}); err != nil {
		t.Fatal(err)
	}
}

type partialCheckFailure struct{ handle domain.ExecutionHandle }

func (e partialCheckFailure) Error() string                                  { return "spawn marker persistence failure" }
func (e partialCheckFailure) PartialExecutionHandle() domain.ExecutionHandle { return e.handle }

type partialCheckRunner struct {
	handle    domain.ExecutionHandle
	ref       domain.ArtifactRef
	recovered bool
}

func (r *partialCheckRunner) Execute(context.Context, domain.CheckExecution) (domain.CheckResult, error) {
	return domain.CheckResult{}, partialCheckFailure{handle: r.handle}
}
func (r *partialCheckRunner) Recover(_ context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	if req.PartialHandle != r.handle {
		return domain.CheckResult{}, domain.ErrEvidenceUnavailable
	}
	r.recovered = true
	return domain.CheckResult{ID: req.Spec.ID, Target: req.Target, DefinitionHash: req.Spec.DefinitionHash, Verdict: domain.Error, Output: r.ref}, nil
}
func TestCheckPartialIdentitySurvivesNewDriverRecovery(t *testing.T) {
	store, svc, _, batch, ref := checkFixture(t)
	ctx := context.Background()
	runner := &partialCheckRunner{handle: domain.ExecutionHandle{Adapter: "process", PID: 123, GroupID: 123, StartIdentity: "birth"}, ref: ref}
	if err := kernel.NewCheckDriver(svc, runner).Execute(ctx, batch.ID, "test"); err == nil {
		t.Fatal("partial failure concealed")
	}
	// Recreate the driver: recovery must use persisted state, not an in-memory error.
	if err := kernel.NewCheckDriver(svc, runner).Recover(ctx, batch.ID, "test"); err != nil || !runner.recovered {
		t.Fatalf("partial identity lost: %v", err)
	}
	saved, err := store.ReadBatch(ctx, batch.ID)
	if err != nil || len(saved.CheckResults) != 1 || saved.CheckResults[0].Verdict != domain.Error {
		t.Fatalf("recovery outcome: %+v %v", saved, err)
	}
}

func TestCheckDrainRecoversIssuedWorkWithoutStartingPendingChecks(t *testing.T) {
	specs := []domain.CheckSpec{}
	for _, id := range []string{"pending", "issued"} {
		specs = append(specs, domain.CheckSpec{ID: id, Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "trusted"})
	}
	state, svc, run, batch, ref := checkFixtureWithSpecs(t, specs)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := svc.BeginCheck(ctx, batch.ID, "issued"); err != nil {
		t.Fatal(err)
	}
	runner := &passCheck{ref: ref}
	driver := kernel.NewCheckDriver(svc, runner)
	if err := driver.DrainRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if err := driver.DrainRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	saved, err := state.ReadBatch(ctx, batch.ID)
	if err != nil || len(saved.CheckResults) != 1 || saved.CheckResults[0].ID != "issued" || runner.calls != 1 {
		t.Fatal(saved, err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.CancelRequested {
		t.Fatal("shutdown changed Run intent", current, err)
	}
	blocker := &deadlineCheck{}
	_, svc2, run2, batch2, _ := checkFixture(t)
	if _, err := svc2.BeginCheck(context.Background(), batch2.ID, "test"); err != nil {
		t.Fatal(err)
	}
	deadline, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	started := time.Now()
	if err := kernel.NewCheckDriver(svc2, blocker).DrainRun(deadline, run2.ID); !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > time.Second {
		t.Fatal("drain lost parent deadline", err)
	}
}

type deadlineCheck struct{}

func (*deadlineCheck) Execute(context.Context, domain.CheckExecution) (domain.CheckResult, error) {
	return domain.CheckResult{}, domain.ErrUnsupported
}
func (*deadlineCheck) Recover(ctx context.Context, _ domain.CheckExecution) (domain.CheckResult, error) {
	<-ctx.Done()
	return domain.CheckResult{}, ctx.Err()
}
