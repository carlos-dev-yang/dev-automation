package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func developmentCoordinator(s *kernel.Service) *kernel.RunDriver {
	return kernel.NewRunDriver(s, kernel.RunDrivers{Development: true, Execution: kernel.NewExecutionDriver(s, &lifecycleExecutor{}), Verification: kernel.NewVerificationDriver(s, nil, nil)})
}

func TestDevelopmentCoordinatorRoutesAcceptedPlanToPolicyWithoutFinishingRun(t *testing.T) {
	for _, mode := range []string{"owner", "within_scope"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			state, initial, run, fs, _ := acceptedDevelopmentPlanning(t)
			current, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := initial.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: current.Version, AdditionalCalls: 5, Reason: "execute approved plan"}); err != nil {
				t.Fatal(err)
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{t: t, fs: fs, mode: mode}), kernel.WithDevelopmentRecovery(&automaticRecoveryPlannerFixture{}, &targetInspection{}))
			driver := developmentCoordinator(service)
			if _, err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal("coordinator rejected accepted planning", err)
			}
			current, err = state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "owner" {
				if current.Status != domain.RunWaiting || current.WaitReason != "approval" || current.PlanRevision != run.PlanRevision {
					t.Fatal("owner decision inferred", current)
				}
				driver = developmentCoordinator(service)
				if _, err := driver.Advance(ctx, run.ID, true); err != nil {
					t.Fatal(err)
				}
				same, err := state.ReadRun(ctx, run.ID)
				if err != nil || !reflect.DeepEqual(same, current) {
					t.Fatal("approval wait repeated", same, err)
				}
			} else if current.Status != domain.RunActive || current.PlanRevision != run.PlanRevision+1 {
				t.Fatal("accepted plan marked complete", current)
			}
			after, err := state.ReadBudget(ctx, run.ID)
			if err != nil || after != before {
				t.Fatal("transition allocated model", after, err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 3 {
				t.Fatal("transition spawned work", attempts, err)
			}
		})
	}
}

func TestDevelopmentCoordinatorConsumesRecoveryButNeverHumanWait(t *testing.T) {
	for _, scenario := range []string{"gate", "work", "human_wait"} {
		queued := scenario != "human_wait"
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			options := []string{}
			if queued {
				if scenario == "work" {
					options = append(options, "work")
				}
				options = append(options, "driver_queued")
			}
			state, _, run, fs, source := failedDevelopmentGate(t, options...)
			planner := &automaticRecoveryPlannerFixture{recoveryPlannerFixture: recoveryPlannerFixture{t: t, fs: fs}, source: source, failure: domain.ErrRecoveryExhausted}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{t: t, fs: fs, mode: "within_scope"}), kernel.WithDevelopmentRecovery(planner, &targetInspection{target: source.Failure.Candidate.Target}))
			for range 2 {
				driver := developmentCoordinator(service)
				if _, err := driver.Advance(ctx, run.ID, true); err != nil {
					t.Fatal(err)
				}
			}
			current, err := service.InspectRun(ctx, run.ID, "owner")
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if queued {
				want = 1
			}
			if current.Run.WaitReason != "decision" || planner.calls != want || (queued && current.RecoveryBlock == nil) {
				t.Fatal("recovery not bounded", current, planner.calls)
			}
		})
	}
}

func TestCoordinatorBeginsIndependentGateWithoutWorkerClaim(t *testing.T) {
	ctx := context.Background()
	state, _, run, fs, _ := acceptedDevelopmentPlanning(t)
	service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{t: t, fs: fs, mode: "within_scope"}), kernel.WithDevelopmentRecovery(&automaticRecoveryPlannerFixture{}, &targetInspection{}))
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: current.Version, AdditionalCalls: 5, Reason: "execute plan"}); err != nil {
		t.Fatal(err)
	}
	driver := developmentCoordinator(service)
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	seedOwnedResource(t, state, run)
	ids, err := state.FindActionCandidates(ctx, 10)
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	ref := evidence(t, fs, "slice result")
	producer := finishWorker(t, state, service, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "slice-head"}}
	if err := service.CaptureCandidate(ctx, producer.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := service.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	check := batch.Checks[0]
	if _, err := service.BeginCheck(ctx, batch.ID, check.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: check.ID, Target: target, DefinitionHash: check.DefinitionHash, Verdict: domain.Pass, Output: ref}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.FinishVerification(ctx, batch.ID, target); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	ids, err = state.FindActionCandidates(ctx, 10)
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal("gate was claimed as worker", err)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		step, err := tx.ReadStep(ctx, ids[0])
		if err != nil {
			return err
		}
		if step.Status != domain.StepVerifying || step.CurrentAttemptID != "" || step.CurrentBatchID == "" {
			t.Fatal("gate invented worker", step)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 4 {
		t.Fatal("gate issued worker", attempts, err)
	}
	after, err := state.ReadBudget(ctx, run.ID)
	if err != nil || after != before {
		t.Fatal("gate claim spent worker budget", after, err)
	}
	// Missing explicit development assembly still denies active development work.
	closed := kernel.NewRunDriver(service, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(service, &lifecycleExecutor{}), Verification: kernel.NewVerificationDriver(service, nil, nil)})
	if _, err := closed.Advance(ctx, run.ID, false); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("admission opened implicitly", err)
	}
}
