package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

type automaticRecoveryPlannerFixture struct {
	recoveryPlannerFixture
	source  domain.DevelopmentRecoverySource
	failure error
	calls   int
}

func (p *automaticRecoveryPlannerFixture) RecoverySource(_ context.Context, _ domain.Run, _ domain.Plan, failure domain.GateFailure) (domain.DevelopmentRecoverySource, error) {
	p.calls++
	if !reflect.DeepEqual(failure, p.source.Failure) {
		return domain.DevelopmentRecoverySource{}, domain.ErrConflict
	}
	return p.source, p.failure
}

func TestAutomaticRecoveryResumesAfterRestartAndLatchesPreparationFailures(t *testing.T) {
	for _, scenario := range []string{"ready", "exhausted", "missing_evidence", "child_timeout", "child_cancelled", "dirty", "cancelled", "cancel_during_compile"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			state, initial, run, fs, source := failedDevelopmentGate(t, "queued")
			if run.Status != domain.RunWaiting || run.WaitReason != "recovery" {
				t.Fatal("automatic work indistinguishable from human wait", run)
			}
			if err := initial.QueueDevelopmentRecovery(ctx, source.Failure.StepID); err != nil {
				t.Fatal(err)
			}
			repeated, err := state.ReadRun(ctx, run.ID)
			if err != nil || !reflect.DeepEqual(repeated, run) {
				t.Fatal("queue replay changed run", repeated, err)
			}
			if _, err := initial.Claim(ctx, source.Failure.StepID); err == nil {
				t.Fatal("queued recovery granted work")
			}
			planner := &automaticRecoveryPlannerFixture{recoveryPlannerFixture: recoveryPlannerFixture{t: t, fs: fs}, source: source}
			switch scenario {
			case "exhausted":
				planner.failure = domain.ErrRecoveryExhausted
			case "missing_evidence":
				planner.failure = domain.ErrEvidenceUnavailable
			case "child_timeout":
				planner.failure = context.DeadlineExceeded
			case "child_cancelled":
				planner.failure = context.Canceled
			}
			if scenario == "cancel_during_compile" {
				planner.after = func() {
					if err := initial.Cancel(ctx, run.ID, "owner"); err != nil {
						t.Fatal(err)
					}
				}
			}
			observer := &targetInspection{target: source.Failure.Candidate.Target, dirty: scenario == "dirty"}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, observer))
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "cancelled" {
				if err := service.Cancel(ctx, run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
			}
			if err := service.AdvanceDevelopmentRecovery(ctx, run.ID); scenario == "cancel_during_compile" {
				if !errors.Is(err, domain.ErrConflict) {
					t.Fatal("cancellation race was not fenced", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			current, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "ready":
				if current.Status != domain.RunActive || current.PlanRevision != run.PlanRevision+1 || planner.calls != 1 {
					t.Fatal("durable recovery did not activate", current, planner.calls)
				}
			case "cancelled", "cancel_during_compile":
				expectedCalls := 0
				if scenario == "cancel_during_compile" {
					expectedCalls = 1
				}
				if current.Status != domain.RunStopping || !current.CancelRequested || planner.calls != expectedCalls {
					t.Fatal("cancellation queued recovery", current, planner.calls)
				}
			default:
				if current.Status != domain.RunWaiting || current.WaitReason != "decision" || current.PlanRevision != run.PlanRevision || planner.calls != 1 {
					t.Fatal("preparation failure not latched", current, planner.calls)
				}
				if err := service.QueueDevelopmentRecovery(ctx, source.Failure.StepID); !errors.Is(err, domain.ErrConflict) {
					t.Fatal("human wait automatically requeued", err)
				}
				events, err := state.Events(ctx, run.ID, 0)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, event := range events {
					if event.Kind == "development.recovery_blocked" && event.EntityID == source.Failure.BatchID {
						found = true
					}
				}
				if !found {
					t.Fatal("blocked recovery reason not recorded")
				}
			}
			// Reconstruct again: failure must not trigger new preparation every poll.
			service = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, observer))
			for range 2 {
				if err := service.AdvanceDevelopmentRecovery(ctx, run.ID); err != nil {
					t.Fatal(err)
				}
			}
			want := 1
			if scenario == "cancelled" {
				want = 0
			}
			if planner.calls != want {
				t.Fatal("automatic preparation repeated", planner.calls)
			}
			calls, err := state.ReadBudget(ctx, run.ID)
			if err != nil || calls != before {
				t.Fatal("preparation spent model budget", calls, err)
			}
			after, err := state.Attempts(ctx, run.ID)
			if err != nil || !reflect.DeepEqual(after, attempts) {
				t.Fatal("preparation issued work", after, err)
			}
		})
	}
}

func TestAutomaticRecoveryCallerCancellationRetainsQueuedPreparation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	state, _, run, fs, source := failedDevelopmentGate(t, "queued")
	planner := &automaticRecoveryPlannerFixture{recoveryPlannerFixture: recoveryPlannerFixture{t: t, fs: fs, after: cancel}, source: source}
	service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, &targetInspection{target: source.Failure.Candidate.Target}))
	if err := service.AdvanceDevelopmentRecovery(ctx, run.ID); !errors.Is(err, context.Canceled) {
		t.Fatal("caller cancellation lost", err)
	}
	current, err := state.ReadRun(context.Background(), run.ID)
	if err != nil || !reflect.DeepEqual(current, run) {
		t.Fatal("caller cancellation latched failure", current, err)
	}
	planner.after = nil
	if err := service.AdvanceDevelopmentRecovery(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	current, err = state.ReadRun(context.Background(), run.ID)
	if err != nil || current.Status != domain.RunActive || current.PlanRevision != run.PlanRevision+1 || planner.calls != 2 {
		t.Fatal("restart did not resume preparation", current, planner.calls, err)
	}
}
