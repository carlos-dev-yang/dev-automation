package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type advisoryFixture struct {
	state *sqlite.Store
	svc   *kernel.Service
	run   domain.Run
	claim domain.Claim
	ref   domain.ArtifactRef
	fs    *evidencefs.Store
}

func newAdvisoryFixture(t *testing.T) advisoryFixture {
	t.Helper()
	ctx := context.Background()
	state, _, run := plannedRunWithChecks(t, []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Args: []string{"test", "./..."}, Required: true, TimeoutMillis: 1000, DefinitionHash: "approved"}})
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	svc := testService(state, kernel.WithEvidence(fs))
	seedOwnedResource(t, state, run)
	ids, _ := state.FindActionCandidates(ctx, 10)
	if _, err := svc.Claim(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	effects, _ := state.PendingEffects(ctx, 10)
	claim, err := svc.BeginStart(ctx, effects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return advisoryFixture{state: state, svc: svc, run: run, claim: claim, fs: fs, ref: evidence(t, fs, "advisory process evidence")}
}

type advisoryRunner struct {
	state             *sqlite.Store
	ref               domain.ArtifactRef
	calls, recoveries int
	fail              bool
}

func (r *advisoryRunner) DescribeCheckCapture(req domain.CheckExecution) (domain.CheckCapture, error) {
	return domain.CheckCapture{AdvisoryID: req.AdvisoryID, CheckID: req.Spec.ID, OperationKey: req.OperationKey}, nil
}
func (r *advisoryRunner) Execute(ctx context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	r.calls++
	err := r.state.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, req.AdvisoryID)
		if err != nil {
			return err
		}
		capture, err := tx.ReadResource(ctx, "check:"+req.OperationKey)
		if err != nil {
			return err
		}
		if e.State != "executing" || capture.Check.AdvisoryID != e.ID || capture.OwnerRunID != e.RunID {
			return domain.ErrConflict
		}
		return nil
	})
	if err != nil {
		return domain.CheckResult{}, err
	}
	if r.fail {
		return domain.CheckResult{}, partialCheckFailure{handle: domain.ExecutionHandle{Adapter: "process", PID: 123, GroupID: 123, StartIdentity: "birth"}}
	}
	return domain.CheckResult{Advisory: true, ID: req.Spec.ID, DefinitionHash: req.Spec.DefinitionHash, Verdict: domain.Pass, Output: r.ref}, nil
}
func (r *advisoryRunner) Recover(_ context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	r.recoveries++
	if req.PartialHandle.StartIdentity != "birth" {
		return domain.CheckResult{}, domain.ErrConflict
	}
	return domain.CheckResult{Advisory: true, ID: req.Spec.ID, DefinitionHash: req.Spec.DefinitionHash, Verdict: domain.Error, Output: r.ref}, nil
}

func TestManagedAdvisoryChecksBoundAuthorityBudgetAndCannotAcceptStep(t *testing.T) {
	f := newAdvisoryFixture(t)
	ctx := context.Background()
	app := api.NewManaged(f.svc, nil)
	principal := api.Principal{AttemptToken: f.claim.Token}
	req := api.Request{SchemaVersion: "v2", CommandID: "check-one", ProjectID: "p", Payload: []byte(`{"check_id":"test"}`)}
	value, err := app.Invoke(ctx, "check", req, principal)
	if err != nil {
		t.Fatal(err)
	}
	first := value.(domain.AdvisoryCheck)
	if first.Status != "pending" || first.AttemptID != f.claim.Attempt.ID || first.RunID != f.run.ID {
		t.Fatal(first)
	}
	replay, err := api.NewManaged(testService(f.state), nil).Invoke(ctx, "check", req, principal)
	if err != nil || replay.(domain.AdvisoryCheck).ID != first.ID {
		t.Fatal(replay, err)
	}
	for _, bad := range []api.Request{
		{SchemaVersion: "v2", CommandID: "new", ProjectID: "foreign", Payload: req.Payload},
		{SchemaVersion: "v2", CommandID: "check-one", ProjectID: "p", Payload: []byte(`{"check_id":"other"}`)},
		{SchemaVersion: "v2", CommandID: "new", ProjectID: "p", Payload: []byte(`{"check_id":"test","args":["malicious"]}`)},
	} {
		if _, err := app.Invoke(ctx, "check", bad, principal); err == nil {
			t.Fatal("accepted unauthorized override", bad)
		}
	}
	if _, err := app.Invoke(ctx, "check", req, api.Principal{Actor: "owner"}); err == nil {
		t.Fatal("owner impersonated live worker")
	}
	runner := &advisoryRunner{state: f.state, ref: f.ref}
	driver := kernel.NewCheckDriver(f.svc, runner)
	if err := driver.ExecuteAdvisory(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"check-two", "check-three"} {
		req.CommandID = command
		value, err = app.Invoke(ctx, "check", req, principal)
		if err != nil {
			t.Fatal(err)
		}
		if err := driver.ExecuteAdvisory(ctx, value.(domain.AdvisoryCheck).ID); err != nil {
			t.Fatal(err)
		}
	}
	req.CommandID = "check-four"
	if _, err := app.Invoke(ctx, "check", req, principal); !errors.Is(err, domain.ErrBudgetExhausted) {
		t.Fatal("unbounded advisory loop", err)
	}
	req.CommandID = "check-one"
	if err := f.svc.Cancel(ctx, f.run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	value, err = app.Invoke(ctx, "check", req, principal)
	if err != nil || value.(domain.AdvisoryCheck).Status != "succeeded" || value.(domain.AdvisoryCheck).Result == nil {
		t.Fatal(value, err)
	}
	if err := driver.ExecuteAdvisory(ctx, first.ID); err == nil || runner.calls != 3 {
		t.Fatal("advisory replay dispatched", err, runner.calls)
	}
	var steps []domain.Step
	err = f.state.Transact(ctx, func(tx ports.StateTx) error {
		var e error
		steps, e = tx.ReadSteps(ctx, f.run.ID, f.run.PlanRevision)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		if s.Status == domain.StepAccepted || s.CurrentBatchID != "" {
			t.Fatal("advisory accepted step", s)
		}
	}
}

func TestAdvisoryUncertainExecutionRecoversOriginalCaptureAfterCancel(t *testing.T) {
	f := newAdvisoryFixture(t)
	ctx := context.Background()
	record, err := f.svc.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test")
	if err != nil {
		t.Fatal(err)
	}
	runner := &advisoryRunner{state: f.state, ref: f.ref, fail: true}
	if err := kernel.NewCheckDriver(f.svc, runner).ExecuteAdvisory(ctx, record.ID); err == nil {
		t.Fatal("lost execution acknowledged")
	}
	if err := f.svc.Cancel(ctx, f.run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.FinishRun(ctx, f.run.ID); err == nil {
		t.Fatal("unresolved check allowed terminal")
	}
	if err := kernel.NewCheckDriver(testService(f.state, kernel.WithEvidence(f.fs)), runner).RecoverAdvisory(ctx, record.ID); err != nil {
		t.Fatal(err)
	}
	again, err := f.svc.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test")
	if err != nil || again.Status != "succeeded" || again.Result.Verdict != domain.Error || runner.calls != 1 || runner.recoveries != 1 {
		t.Fatal(again, err, runner.calls, runner.recoveries)
	}
}

func TestPendingAdvisoryCannotStartDuringRecoveryOrAfterCancellation(t *testing.T) {
	f := newAdvisoryFixture(t)
	ctx := context.Background()
	p, err := f.svc.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test")
	if err != nil {
		t.Fatal(err)
	}
	runner := &advisoryRunner{state: f.state, ref: f.ref}
	driver := kernel.NewCheckDriver(f.svc, runner)
	if handled, err := driver.AdvanceAdvisory(ctx, f.run.ID, true); err != nil || handled || runner.calls != 0 {
		t.Fatal(handled, err, runner.calls)
	}
	if err := f.svc.Cancel(ctx, f.run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	// A cancelled pending request needs no input/artifact I/O or process call.
	driver = kernel.NewCheckDriver(testService(f.state, kernel.WithExecutionInputs(rejectedInputs{})), runner)
	if handled, err := driver.AdvanceAdvisory(ctx, f.run.ID, false); err != nil || !handled || runner.calls != 0 {
		t.Fatal(handled, err, runner.calls)
	}
	got, err := f.svc.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test")
	if err != nil || got.ID != p.ID || got.Status != "cancelled" {
		t.Fatal(got, err)
	}
	resources, err := f.state.Resources(ctx, f.run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range resources {
		if r.Kind == "check_capture" {
			t.Fatal("cancelled pending check allocated resource", r)
		}
	}
}

func TestAdvisoryEvidenceFailuresCannotAcknowledgeOrSupplyFormalGate(t *testing.T) {
	f := newAdvisoryFixture(t)
	ctx := context.Background()
	denied := testService(f.state, kernel.WithExecutionInputs(rejectedInputs{}))
	if _, err := denied.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test"); err == nil {
		t.Fatal("input loss accepted")
	}
	p, err := f.svc.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test")
	if err != nil {
		t.Fatal(err)
	}
	runner := &advisoryRunner{state: f.state, ref: domain.ArtifactRef{ID: "missing", Hash: "missing", Size: 2}}
	if err := kernel.NewCheckDriver(f.svc, runner).ExecuteAdvisory(ctx, p.ID); err == nil {
		t.Fatal("missing result evidence acknowledged")
	}
	got, err := f.svc.RequestAdvisoryCheck(ctx, f.claim.Token, "p", "once", "test")
	if err != nil || got.Status != "executing" || got.Result != nil {
		t.Fatal("unrecorded result became success", got, err)
	}
	if err := kernel.NewCheckDriver(f.svc, runner).ExecuteAdvisory(ctx, p.ID); err == nil || runner.calls != 1 {
		t.Fatal("uncertain result replayed", err, runner.calls)
	}
	state, svc, _, batch, ref := checkFixture(t)
	if _, err := svc.BeginCheck(ctx, batch.ID, "test"); err != nil {
		t.Fatal(err)
	}
	result := domain.CheckResult{ID: "test", Target: batch.Target, DefinitionHash: batch.Checks[0].DefinitionHash, Verdict: domain.Pass, Output: ref, Advisory: true}
	if err := svc.RecordCheck(ctx, batch.ID, result); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("advisory passed formal record", err)
	}
	saved, err := state.ReadBatch(ctx, batch.ID)
	if err != nil || len(saved.CheckResults) != 0 {
		t.Fatal(saved, err)
	}
}
