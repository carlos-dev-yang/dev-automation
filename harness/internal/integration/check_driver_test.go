package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"testing"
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
	store, _, run := plannedRunWithChecks(t, []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "trusted"}})
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(store, kernel.WithEvidence(fs))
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
