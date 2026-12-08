package integration_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestReviewOnlySliceAcceptsObservedProgressWithoutPretendingQualityPassed(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		t.Run(map[bool]string{false: "clean", true: "dirty"}[dirty], func(t *testing.T) {
			ctx := context.Background()
			state, svc, run, fs, gate := acceptedDevelopmentPlanning(t)
			run, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 5, Reason: "execute review-only slice"}); err != nil {
				t.Fatal(err)
			}
			run, err = state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "within_scope", deferred: true}))
			command := domain.DevelopmentCommand{CommandID: "activate", ExpectedVersion: run.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: gate.Target}
			activation, err := service.ActivateDevelopment(ctx, run.ID, "", command)
			if err != nil {
				t.Fatal(err)
			}
			seedOwnedResource(t, state, run)
			ids, err := state.FindActionCandidates(ctx, 10)
			if err != nil || len(ids) != 1 {
				t.Fatal(ids, err)
			}
			ref := evidence(t, fs, "review-only committed work evidence")
			worker := finishWorker(t, state, service, ids[0], false, ref)
			target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "review-only-candidate"}}
			if err := service.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{Target: target, Manifest: ref, Report: ref, OwnershipKnown: true}); err != nil {
				t.Fatal(err)
			}
			batch, err := service.BeginVerification(ctx, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			if !batch.ReviewDeferred || len(batch.Checks) != 0 || len(batch.Roles) != 0 {
				t.Fatal("review-only slice invented checks/evaluators", batch)
			}
			if _, err := service.FinishVerification(ctx, batch.ID, target); !errors.Is(err, domain.ErrUnsupported) {
				t.Fatal("caller assertion replaced fresh observation", err)
			}
			observer := &targetInspection{target: target, dirty: dirty}
			if err := kernel.NewVerificationDriver(service, nil, observer).Advance(ctx, batch.ID); err != nil {
				t.Fatal(err)
			}
			done, err := state.ReadBatch(ctx, batch.ID)
			if err != nil {
				t.Fatal(err)
			}
			if observer.calls != 1 || len(done.Members) != 0 {
				t.Fatal("missing physical observation or extra AI", observer, done)
			}
			if dirty {
				if done.Result.Result != domain.Error {
					t.Fatal("dirty progress accepted", done)
				}
			} else {
				if done.Result.Result != domain.Pass || !slices.Contains(done.Result.Reasons, "quality_deferred_to_final") {
					t.Fatal("structural progress claimed quality", done)
				}
				if err := service.AdvancePlan(ctx, run.ID); err != nil {
					t.Fatal(err)
				}
				next, err := state.FindActionCandidates(ctx, 10)
				if err != nil || len(next) != 1 {
					t.Fatal(next, err)
				}
				final, err := service.BeginVerification(ctx, next[0])
				if err != nil {
					t.Fatal(err)
				}
				if final.ReviewDeferred || len(final.Roles) != 2 || len(final.Checks) != 1 || !final.Checks[0].Required {
					t.Fatal("lost final verification", final)
				}
			}
			if _, err := service.FinishRun(ctx, run.ID); err == nil {
				t.Fatal("progress-only Slice finished Run")
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 4 {
				t.Fatal("extra model calls", attempts, err)
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				plan, err := tx.ReadPlan(ctx, run.ID, activation.Revision)
				if err != nil {
					return err
				}
				altered := plan.Plan
				altered.Workflow = "quick-code"
				if err := altered.Validate(); err == nil {
					t.Fatal("quick workflow used deferred review opt-out")
				}
				plan.Plan.Steps = plan.Plan.Steps[:1]
				if err := plan.Plan.Validate(); err == nil {
					t.Fatal("deferred review without mandatory final accepted")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
