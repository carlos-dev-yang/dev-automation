package integration_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type recoveryPlannerFixture struct {
	t     *testing.T
	fs    *evidencefs.Store
	after func()
	alter func(*domain.Plan)
}

func (p recoveryPlannerFixture) CompileRecovery(_ context.Context, _ domain.Run, parent domain.Plan, source domain.DevelopmentRecoverySource) (domain.Plan, error) {
	plan := parent
	plan.Recovery = &source
	plan.Steps = append([]domain.StepSpec(nil), parent.Steps...)
	plan.Steps[0].Name = "recovery:" + source.OriginStep
	plan.Snapshot = evidence(p.t, p.fs, "fixed recovery proposal")
	plan.ContractHash, plan.InputRef = plan.Snapshot.ID, plan.Snapshot.ID
	if p.alter != nil {
		p.alter(&plan)
	}
	if p.after != nil {
		p.after()
	}
	return plan, nil
}

func failedDevelopmentGate(t *testing.T, at ...string) (*sqlite.Store, *kernel.Service, domain.Run, *evidencefs.Store, domain.DevelopmentRecoverySource) {
	t.Helper()
	ctx := context.Background()
	state, initial, run, fs, gate := acceptedDevelopmentPlanning(t, "recovery")
	run, err := state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initial.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 20, Reason: "execute and recover"}); err != nil {
		t.Fatal(err)
	}
	run, err = state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "within_scope"}))
	if _, err := svc.ActivateDevelopment(ctx, run.ID, "", domain.DevelopmentCommand{CommandID: "activate", ExpectedVersion: run.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: gate.Target}); err != nil {
		t.Fatal(err)
	}
	seedOwnedResource(t, state, run)
	ids, err := state.FindActionCandidates(ctx, 10)
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	ref := evidence(t, fs, "execution and failed check evidence")
	producer := finishWorker(t, state, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "failed-commit"}}
	if err := svc.CaptureCandidate(ctx, producer.ID, domain.CandidateObservation{Target: target, Manifest: ref, Report: ref, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	stages := 2
	if len(at) > 0 && at[0] == "work" {
		stages = 1
	}
	for stage := 0; stage < stages; stage++ {
		if stage == 1 {
			if err := svc.AdvancePlan(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			ids, err = state.FindActionCandidates(ctx, 10)
			if err != nil || len(ids) != 1 {
				t.Fatal(ids, err)
			}
		}
		batch, err := svc.BeginVerification(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		check := batch.Checks[0]
		if _, err := svc.BeginCheck(ctx, batch.ID, check.ID); err != nil {
			t.Fatal(err)
		}
		verdict := domain.Pass
		if stage == stages-1 {
			verdict = domain.Fail
		}
		if err := svc.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: check.ID, Target: target, DefinitionHash: check.DefinitionHash, Verdict: verdict, Output: ref}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.FinishVerification(ctx, batch.ID, target); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(at, "driver_queued") {
		coordinatorService := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "within_scope"}), kernel.WithDevelopmentRecovery(&automaticRecoveryPlannerFixture{}, &targetInspection{}))
		if _, err := developmentCoordinator(coordinatorService).Advance(ctx, run.ID, false); err != nil {
			t.Fatal(err)
		}
	} else if slices.Contains(at, "queued") {
		if err := svc.QueueDevelopmentRecovery(ctx, ids[0]); err != nil {
			t.Fatal(err)
		}
	} else if err := svc.WaitForVerificationDecision(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	view, err := svc.InspectRun(ctx, run.ID, "owner")
	if err != nil || view.GateFailure == nil {
		t.Fatal(view, err)
	}
	run, err = state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var parent domain.PlanRecord
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		parent, err = tx.ReadPlan(ctx, run.ID, run.PlanRevision)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	source := domain.DevelopmentRecoverySource{ParentSnapshot: parent.Plan.Snapshot, ParentRevision: run.PlanRevision, Sequence: 1, OriginStep: view.GateFailure.StepName, ExecutedThrough: view.GateFailure.StepName, Failure: *view.GateFailure}
	return state, svc, run, fs, source
}

func TestRecoveryActivationPreservesFailureAndSpendingAndReplaysAfterRestart(t *testing.T) {
	ctx := context.Background()
	state, _, run, fs, source := failedDevelopmentGate(t)
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	observer := &lockedRecoveryInspection{targetInspection: targetInspection{target: source.Failure.Candidate.Target}}
	planner := recoveryPlannerFixture{t: t, fs: fs}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, observer))
	var wg sync.WaitGroup
	results := make([]domain.PlanRecord, 2)
	failures := make([]error, 2)
	for i := range 2 {
		wg.Go(func() { results[i], failures[i] = svc.ActivateRecovery(ctx, run.ID, run.Version, source) })
	}
	wg.Wait()
	for _, err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	result := results[0]
	if result.Revision != run.PlanRevision+1 || !reflect.DeepEqual(result.Plan.Recovery, &source) || !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("concurrent activations diverged", results)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunActive || current.PlanRevision != result.Revision || current.WaitReason != "" {
		t.Fatal(current, err)
	}
	calls, err := state.ReadBudget(ctx, run.ID)
	if err != nil || calls != before {
		t.Fatal("activation reset costs", calls, err)
	}
	after, err := state.Attempts(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(after, attempts) {
		t.Fatal("activation issued work", after, err)
	}
	observations := observer.calls
	if observations < 1 || observations > 2 {
		t.Fatal("activation did not freshly observe source", observer.calls)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		old, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
		if err != nil {
			return err
		}
		if len(old) != 2 || old[0].Status != domain.StepAccepted || old[1].Status != domain.StepRejected {
			t.Fatal("history rewritten", old)
		}
		failed, err := tx.ReadBatch(ctx, source.Failure.BatchID)
		if err != nil {
			return err
		}
		if failed.Version != source.Failure.BatchVersion || failed.Result.Result != domain.Fail {
			t.Fatal("failed batch rewritten", failed)
		}
		next, err := tx.ReadSteps(ctx, run.ID, result.Revision)
		if err != nil {
			return err
		}
		if len(next) != 2 || next[0].Status != domain.StepReady || next[1].Status != domain.StepPending {
			t.Fatal("incorrect recovery entry", next)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, observer))
	replay, err := svc.ActivateRecovery(ctx, run.ID, run.Version, source)
	if err != nil || !reflect.DeepEqual(replay, result) || observer.calls != observations {
		t.Fatal("recovery replay duplicated activation", replay, err)
	}
	altered := source
	altered.Failure.BatchVersion++
	if _, err := svc.ActivateRecovery(ctx, run.ID, run.Version, altered); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("changed replay accepted", err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateRecovery(ctx, run.ID, run.Version, source); err != nil {
		t.Fatal("durable replay unavailable", err)
	}
	stopped, err := state.ReadRun(ctx, run.ID)
	if err != nil || !stopped.CancelRequested || stopped.Status != domain.RunStopping {
		t.Fatal("replay revived cancelled run", stopped, err)
	}
}

func TestRecoveryActivationRefusesUnsafeSourcesAndRollsBack(t *testing.T) {
	for _, scenario := range []string{"dirty", "head_changed", "stale", "missing_evidence", "cancel_during_compile", "changed_failure", "altered_plan", "event_failure"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			state, initial, run, fs, source := failedDevelopmentGate(t)
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			observer := &targetInspection{target: source.Failure.Candidate.Target, dirty: scenario == "dirty"}
			if scenario == "head_changed" {
				observer.target = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "external"}}
			}
			planner := recoveryPlannerFixture{t: t, fs: fs}
			if scenario == "cancel_during_compile" {
				planner.after = func() {
					if err := initial.Cancel(ctx, run.ID, "owner"); err != nil {
						t.Fatal(err)
					}
				}
			}
			if scenario == "altered_plan" {
				planner.alter = func(p *domain.Plan) { p.BudgetCalls++ }
			}
			if scenario == "changed_failure" {
				source.Failure.Result.Reasons = []string{"invented"}
			}
			var e ports.EvidenceStore = fs
			if scenario == "missing_evidence" {
				e = missingDevelopmentEvidence{fs, source.Failure.Checks[0].Output.ID}
			}
			var store ports.StateStore = state
			if scenario == "event_failure" {
				store = rejectRecoveryEventStore{state}
			}
			svc := testService(store, kernel.WithEvidence(e), kernel.WithDevelopmentRecovery(planner, observer))
			version := run.Version
			if scenario == "stale" {
				version--
			}
			if _, err := svc.ActivateRecovery(ctx, run.ID, version, source); err == nil {
				t.Fatal("unsafe recovery activated", scenario)
			}
			current, err := state.ReadRun(ctx, run.ID)
			if err != nil || current.PlanRevision != run.PlanRevision {
				t.Fatal("partial revision survived", current, err)
			}
			calls, err := state.ReadBudget(ctx, run.ID)
			if err != nil || calls != before {
				t.Fatal("rejected recovery changed costs", calls, err)
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				_, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision+1)
				if !errors.Is(err, domain.ErrNotFound) {
					t.Fatal("partial plan survived", err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type rejectRecoveryEventStore struct{ ports.StateStore }
type rejectRecoveryEventTx struct{ ports.StateTx }

func (s rejectRecoveryEventStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectRecoveryEventTx{tx}) })
}
func (t rejectRecoveryEventTx) AppendEvent(ctx context.Context, event domain.Event) error {
	if event.Kind == "development.recovery_activated" {
		return errors.New("injected event failure")
	}
	return t.StateTx.AppendEvent(ctx, event)
}

type lockedRecoveryInspection struct {
	sync.Mutex
	targetInspection
}

func (o *lockedRecoveryInspection) ObserveTarget(ctx context.Context, r domain.Resource, repo string) (domain.TargetObservation, error) {
	o.Lock()
	defer o.Unlock()
	return o.targetInspection.ObserveTarget(ctx, r, repo)
}

func TestCommittedSliceFailureUsesBoundedRecoveryWithoutWorkerDecisionReplay(t *testing.T) {
	ctx := context.Background()
	state, _, run, fs, source := failedDevelopmentGate(t, "work")
	if source.Failure.StepName != "slice:a" || source.OriginStep != "slice:a" {
		t.Fatal("failed Slice scope lost", source)
	}
	view, err := testService(state, kernel.WithEvidence(fs)).InspectRun(ctx, run.ID, "owner")
	if err != nil || view.Decision != nil || view.GateFailure == nil {
		t.Fatal("invented manual worker resume for bounded recovery", view, err)
	}
	old, err := state.ReadCandidate(ctx, source.Failure.StepID)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		step, err := tx.ReadStep(ctx, source.Failure.StepID)
		if err == nil && step.CurrentAttemptID != old.AttemptID {
			t.Fatal("lost original Slice producer", step)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(recoveryPlannerFixture{t: t, fs: fs}, &targetInspection{target: old.Target}))
	next, err := svc.ActivateRecovery(ctx, run.ID, run.Version, source)
	if err != nil || next.Plan.Steps[0].Name != "recovery:slice:a" || next.Revision != run.PlanRevision+1 {
		t.Fatal("Slice failure could not activate bounded recovery", next, err)
	}
	actual, err := state.ReadCandidate(ctx, source.Failure.StepID)
	if err != nil || !reflect.DeepEqual(actual, old) {
		t.Fatal("failed candidate rewritten", actual, err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 4 {
		t.Fatal("recovery activation fabricated work", attempts, err)
	}
}
