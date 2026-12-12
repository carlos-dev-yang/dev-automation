package integration_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func validatedIntegrationRun(t *testing.T) (*sqlite.Store, *evidencefs.Store, *kernel.Service, domain.Run, string) {
	t.Helper()
	state, fs, svc, run, oid := verifiedIntegrationRun(t, domain.GoalValidated)
	done, err := svc.FinishRun(t.Context(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return state, fs, svc, done, oid
}
func verifiedIntegrationRun(t *testing.T, goal domain.CompletionGoal) (*sqlite.Store, *evidencefs.Store, *kernel.Service, domain.Run, string) {
	t.Helper()
	state, _, run := plannedRunForGoal(t, goal, []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}})
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	svc := testService(state, kernel.WithEvidence(fs))
	run, oid := verifyCandidateJourney(t, state, fs, svc, run)
	return state, fs, svc, run, oid
}

func verifyCandidateJourney(t *testing.T, state *sqlite.Store, fs *evidencefs.Store, svc *kernel.Service, run domain.Run) (domain.Run, string) {
	t.Helper()
	ctx := context.Background()
	var err error
	var ids []domain.StepID
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		steps, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
		if err != nil {
			return err
		}
		ids = []domain.StepID{steps[0].ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ref := evidence(t, fs, "durable candidate evidence")
	worker := finishWorker(t, state, svc, ids[0], false, ref)
	oid := strings.Repeat("a", 40)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: run.Request.RepoID, OID: oid}}
	if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	var observed string
	for _, check := range batch.Checks {
		output := evidence(t, fs, "fixture check "+check.ID+" passed on "+oid)
		if check.Required {
			observed = output.ID
		}
		if _, err := svc.BeginCheck(ctx, batch.ID, check.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: check.ID, Target: target, DefinitionHash: check.DefinitionHash, Verdict: domain.Pass, Output: output}); err != nil {
			t.Fatal(err)
		}
	}
	claims, err := svc.AllocateEvaluators(ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range claims {
		var effect domain.Effect
		if err := state.Transact(ctx, func(tx ports.StateTx) error { var err error; effect, err = tx.FindStartEffect(ctx, a.ID); return err }); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.BeginStart(ctx, effect.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordStart(ctx, effect.ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fake", StartIdentity: string(a.ID)}}); err != nil {
			t.Fatal(err)
		}
		report := domain.Report{SchemaVersion: "v2", Role: a.Role, Target: target, ContractHash: batch.ContractHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: append([]string{}, batch.Requirements...), Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{ref.ID}}
		if slices.Contains(batch.Requirements, domain.IntentReview) {
			if observed == "" || observed == ref.ID {
				t.Fatal("no separate required check evidence")
			}
			report.EvidenceRefs = append(report.EvidenceRefs, observed)
			report.Comparison = &domain.IntentComparison{Batch: batch.ID, Producer: worker.ID, Original: run.Request.Text, Answers: []string{}, Observed: observed, Assessment: "Compared the requested main.go fix with the required check on the resumed candidate."}
		}
		raw, err := domain.EncodeStrict(report)
		if err != nil {
			t.Fatal(err)
		}
		output := evidence(t, fs, string(raw))
		if err := svc.RegisterEvidence(ctx, output); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordStopped(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordCollected(ctx, a.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: output.ID}); err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordEvaluationOutput(ctx, a.ID, output); err != nil {
			t.Fatal(err)
		}
	}
	if outcome, err := svc.FinishVerification(ctx, batch.ID, target); err != nil || outcome.Result != domain.Pass {
		t.Fatal("candidate failed verification", outcome, err)
	}
	run, err = state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return run, oid
}

type localIntegrator struct {
	duringObservation   func()
	calls, observations int
	notSent             bool
	oid                 string
	fail                bool
	before              func()
}

func (a *localIntegrator) IntegrateLocal(_ context.Context, r domain.LocalIntegration) (string, error) {
	a.calls++
	if a.notSent {
		return "", &domain.LocalIntegrationNotSent{Cause: domain.ErrConflict}
	}
	if a.before != nil {
		a.before()
	}
	a.oid = r.Command.CandidateOID
	if a.fail {
		return "", errors.New("reply lost after ref update")
	}
	return a.oid, nil
}
func (a *localIntegrator) ObserveLocalIntegration(context.Context, domain.LocalIntegration) (string, error) {
	a.observations++
	if a.duringObservation != nil {
		a.duringObservation()
	}
	return a.oid, nil
}

func TestLocalIntegrationHasExplicitAuthorityAndRecoversWithoutReapplying(t *testing.T) {
	state, fs, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	cmd := domain.LocalIntegrationCommand{CommandID: "integrate-one", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "owner requests local stable integration"}
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "foreign", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	wrong := cmd
	wrong.CandidateOID = strings.Repeat("c", 40)
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", wrong); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unverified candidate issued", err)
	}
	remote := cmd
	remote.StableRef = "refs/remotes/origin/main"
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", remote); err == nil {
		t.Fatal("remote fallback accepted")
	}
	request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, LocalIntegration: &cmd}
	if _, err := api.NewManaged(svc, nil).Control(ctx, "integrate_local", request, api.Principal{AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("worker obtained integration authority", err)
	}
	intent, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", cmd)
	if err != nil {
		t.Fatal(err)
	}
	same, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", cmd)
	if err != nil || same.EffectID != intent.EffectID {
		t.Fatal(same, err)
	}
	changed := cmd
	changed.Reason = "replace approved payload"
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	adapter := &localIntegrator{fail: true}
	adapter.before = func() {
		stored, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
		if err != nil || stored.Status != "executing" || stored.Command.CandidateOID != oid {
			t.Fatal("intent missing before effect", stored, err)
		}
	}
	driver := kernel.NewLocalIntegrationDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	unknown, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || unknown.Status != "unknown" {
		t.Fatal(unknown, err)
	}
	if err := driver.Advance(ctx, run.ID, false); err != nil || adapter.calls != 1 {
		t.Fatal("unknown replayed", err, adapter)
	}
	svc = testService(state, kernel.WithEvidence(fs))
	driver = kernel.NewLocalIntegrationDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	observed, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || observed.Status != "succeeded" || observed.ResultingOID != oid || observed.ObservedAt == 0 || observed.BatchID == "" || observed.ContractHash == "" || adapter.calls != 1 || adapter.observations != 1 {
		t.Fatal(observed, err, adapter)
	}
	if err := driver.Advance(ctx, run.ID, true); err != nil || adapter.observations != 1 {
		t.Fatal("completed effect observed again", err)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	if current.Version != run.Version || current.Status != domain.RunDone || current.Request.Goal != domain.GoalValidated || len(attempts) != 3 {
		t.Fatal("integration rewrote completed goal", current, len(attempts))
	}
}

func TestLocalIntegrationPendingCancellationDoesNotRewriteRunOrDispatch(t *testing.T) {
	state, _, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	command := domain.LocalIntegrationCommand{CommandID: "cancel-before-send", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "explicit approval"}
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelLocalIntegration(ctx, run.ID, "foreign", run.Version); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	cancelled, err := svc.CancelLocalIntegration(ctx, run.ID, "owner", run.Version)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatal(cancelled, err)
	}
	adapter := &localIntegrator{}
	if err := kernel.NewLocalIntegrationDriver(svc, adapter).Advance(ctx, run.ID, false); err != nil || adapter.calls != 0 {
		t.Fatal("cancelled intent sent", err, adapter)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	if current.Status != domain.RunDone || current.Version != run.Version {
		t.Fatal(current)
	}
}

type rejectIntegrationRecord struct {
	ports.StateStore
	reject bool
}

func (s *rejectIntegrationRecord) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectIntegrationTx{StateTx: tx, parent: s}) })
}

type rejectIntegrationTx struct {
	ports.StateTx
	parent *rejectIntegrationRecord
}

func (t rejectIntegrationTx) WriteManagedEffect(ctx context.Context, e domain.Effect, from string) error {
	if t.parent.reject && e.Kind == "local_integrate" && e.State == "succeeded" {
		return errors.New("integration commit lost")
	}
	return t.StateTx.WriteManagedEffect(ctx, e, from)
}
func TestLocalIntegrationEvidenceAndLostCommitKeepIntentRecoverable(t *testing.T) {
	state, fs, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	final, err := kernel.NewFinalizationDriver(svc, nil).Advance(ctx, run.ID)
	if err != nil || final.Status != "complete" {
		t.Fatal(final, err)
	}
	command := domain.LocalIntegrationCommand{CommandID: "lost-commit", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "explicit approval"}
	intent, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", command)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := state.DispatchRuns(ctx, "", 10)
	if err != nil || len(ids) != 1 || ids[0] != run.ID {
		t.Fatal("completed cleanup hid integration intent", ids, err)
	}
	adapter := &localIntegrator{}
	unavailable := testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: intent.Candidate.Manifest.ID}))
	if err := kernel.NewLocalIntegrationDriver(unavailable, adapter).Advance(ctx, run.ID, false); !errors.Is(err, domain.ErrEvidenceUnavailable) || adapter.calls != 0 {
		t.Fatal("missing evidence still dispatched", err)
	}
	wrapped := &rejectIntegrationRecord{StateStore: state, reject: true}
	failing := testService(wrapped, kernel.WithEvidence(fs))
	if err := kernel.NewLocalIntegrationDriver(failing, adapter).Advance(ctx, run.ID, false); err == nil || adapter.calls != 1 {
		t.Fatal("record failure hidden", err)
	}
	current, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || current.Status != "executing" {
		t.Fatal(current, err)
	}
	if _, err := svc.CancelLocalIntegration(ctx, run.ID, "owner", run.Version); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("in-flight action falsely cancelled", err)
	}
	if err := kernel.NewLocalIntegrationDriver(svc, adapter).Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	current, err = svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || current.Status != "succeeded" || adapter.calls != 1 || adapter.observations != 1 {
		t.Fatal(current, err, adapter)
	}
}

func TestLocalIntegrationUnknownObservationRemainsAWaitAfterCleanupCompletes(t *testing.T) {
	_, _, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	command := domain.LocalIntegrationCommand{CommandID: "ambiguous", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "explicit approval"}
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	adapter := &localIntegrator{fail: true}
	integration := kernel.NewLocalIntegrationDriver(svc, adapter)
	if err := integration.Advance(ctx, run.ID, false); err == nil {
		t.Fatal("ambiguous call hidden")
	}
	adapter.oid = command.ExpectedStableOID
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Integration: integration, Finalization: kernel.NewFinalizationDriver(svc, nil)})
	complete, err := driver.Advance(ctx, run.ID, true)
	if err != nil || complete || adapter.observations != 1 {
		t.Fatal("unknown observation retried or discarded", complete, err, adapter)
	}
	for range 3 {
		complete, err = driver.Advance(ctx, run.ID, false)
		if err != nil || complete || adapter.calls != 1 || adapter.observations != 1 {
			t.Fatal("unknown did not remain a wait", complete, err, adapter)
		}
	}
}

func TestLocalIntegrationPreflightRejectionIsNotAnUnknownWrite(t *testing.T) {
	_, _, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	command := domain.LocalIntegrationCommand{CommandID: "not-sent", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "explicit approval"}
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	adapter := &localIntegrator{notSent: true}
	driver := kernel.NewLocalIntegrationDriver(svc, adapter)
	if err := driver.Advance(ctx, run.ID, false); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	current, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || current.Status != "failed" || current.ResultingOID != "" {
		t.Fatal(current, err)
	}
	if err := driver.Advance(ctx, run.ID, true); err != nil || adapter.calls != 1 || adapter.observations != 0 {
		t.Fatal("preflight failed action retried", err, adapter)
	}
}

func TestLocalIntegrationRecoveryDoesNotRepeatWhenFinalizationFails(t *testing.T) {
	state, fs, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	command := domain.LocalIntegrationCommand{CommandID: "observe-once", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "explicit approval"}
	if _, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	adapter := &localIntegrator{fail: true}
	if err := kernel.NewLocalIntegrationDriver(svc, adapter).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	final, err := state.ReadFinalization(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	broken := testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: final.Manifest.ID}))
	adapter.oid = command.ExpectedStableOID
	driver := kernel.NewRunDriver(broken, kernel.RunDrivers{Integration: kernel.NewLocalIntegrationDriver(broken, adapter), Finalization: kernel.NewFinalizationDriver(broken, nil)})
	for range 3 {
		if _, err := driver.Advance(ctx, run.ID, true); !errors.Is(err, domain.ErrEvidenceUnavailable) {
			t.Fatal("fixture did not block finalization", err)
		}
	}
	if adapter.observations != 1 || adapter.calls != 1 {
		t.Fatal("finalization failure repeated local observation", adapter)
	}
}

func TestLocalIntegrationEvidenceLossCannotSkipOwnedOperationRecovery(t *testing.T) {
	state, fs, svc, run, oid := validatedIntegrationRun(t)
	ctx := context.Background()
	command := domain.LocalIntegrationCommand{CommandID: "recover-before-proof", ExpectedRunVersion: run.Version, StableRef: "refs/heads/main", ExpectedStableOID: strings.Repeat("b", 40), CandidateOID: oid, Reason: "explicit approval"}
	intent, err := svc.RequestLocalIntegration(ctx, run.ID, "owner", command)
	if err != nil {
		t.Fatal(err)
	}
	adapter := &localIntegrator{fail: true}
	if err := kernel.NewLocalIntegrationDriver(svc, adapter).Advance(ctx, run.ID, false); err == nil {
		t.Fatal("lost response hidden")
	}
	broken := testService(state, kernel.WithEvidence(rejectCleanupEvidence{EvidenceStore: fs, id: intent.Candidate.Manifest.ID}))
	driver := kernel.NewLocalIntegrationDriver(broken, adapter)
	for range 2 {
		if err := driver.Advance(ctx, run.ID, true); err != nil {
			t.Fatal("recorded recovery blocker became retry error", err)
		}
	}
	got, err := svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || got.Status != "unknown" || got.ResultingOID != "" || got.ObservedOID != oid || adapter.observations != 1 || adapter.calls != 1 {
		t.Fatal("evidence loss skipped retirement or accepted integration", got, err, adapter)
	}
	if err := kernel.NewLocalIntegrationDriver(svc, adapter).Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err = svc.ReadLocalIntegration(ctx, run.ID, "owner")
	if err != nil || got.Status != "succeeded" || adapter.observations != 2 || adapter.calls != 1 {
		t.Fatal("restored proof did not recover existing result", got, err, adapter)
	}
}
