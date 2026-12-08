package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type failingDevelopmentPlanner struct {
	developmentPlanner
	failure error
	calls   int
}

func (p *failingDevelopmentPlanner) CompileDevelopment(ctx context.Context, run domain.Run, parent domain.Plan, source domain.DevelopmentSource) (domain.Plan, error) {
	p.calls++
	if p.failure != nil {
		return domain.Plan{}, p.failure
	}
	return p.developmentPlanner.CompileDevelopment(ctx, run, parent, source)
}

func TestDevelopmentActivationFailureWaitsForExplicitFixedTargetApproval(t *testing.T) {
	for _, scenario := range []string{"compiler_timeout", "budget", "missing_evidence"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			state, initial, run, fs, gate := acceptedDevelopmentPlanning(t)
			current, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			planner := &failingDevelopmentPlanner{developmentPlanner: developmentPlanner{t: t, fs: fs, mode: "within_scope"}}
			if scenario != "budget" {
				if scenario == "compiler_timeout" {
					planner.failure = context.DeadlineExceeded
				}
				if _, err := initial.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: current.Version, AdditionalCalls: 5, Reason: "execute plan"}); err != nil {
					t.Fatal(err)
				}
			}
			var e ports.EvidenceStore = fs
			if scenario == "missing_evidence" {
				e = missingDevelopmentEvidence{fs, gate.PlanningContext.Body.ID}
			}
			service := testService(state, kernel.WithEvidence(e), kernel.WithDevelopmentPlanner(planner), kernel.WithDevelopmentRecovery(&automaticRecoveryPlannerFixture{}, &targetInspection{}))
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				driver := developmentCoordinator(service)
				if _, err := driver.Advance(ctx, run.ID, true); err != nil {
					t.Fatal("preparation failure not latched", err)
				}
			}
			view, err := service.InspectRun(ctx, run.ID, "owner")
			if err != nil {
				t.Fatal(err)
			}
			expectedCalls := 1
			if scenario == "missing_evidence" {
				expectedCalls = 0
			}
			if view.Run.Status != domain.RunWaiting || view.Run.WaitReason != "approval" || view.ActivationBlock == nil || view.ActivationBlock.BatchID != gate.ID || view.Run.PlanRevision != run.PlanRevision || planner.calls != expectedCalls {
				t.Fatal("activation retry loop or lost blocker", view, planner.calls)
			}
			want := "preparation_failed"
			if scenario == "budget" {
				want = domain.ErrBudgetExhausted.Error()
			}
			if scenario == "missing_evidence" {
				want = domain.ErrEvidenceUnavailable.Error()
			}
			if view.ActivationBlock.Code != want {
				t.Fatal("wrong blocker", view.ActivationBlock)
			}
			after, err := state.ReadBudget(ctx, run.ID)
			if err != nil || after != before {
				t.Fatal("blocked activation spent budget", after, err)
			}
			planner.failure = nil
			service = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(planner), kernel.WithDevelopmentRecovery(&automaticRecoveryPlannerFixture{}, &targetInspection{}))
			if scenario == "budget" {
				if _, err := service.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: view.Run.Version, AdditionalCalls: 5, Reason: "fund fixed blueprint"}); err != nil {
					t.Fatal(err)
				}
			}
			review, err := service.ReadDevelopmentReview(ctx, run.ID, "owner")
			if err != nil {
				t.Fatal(err)
			}
			application := api.NewManaged(service, nil)
			request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Development: &domain.DevelopmentCommand{CommandID: "explicit-retry", ExpectedVersion: review.RunVersion, GateBatchID: review.Source.GateBatchID, GateBatchVersion: review.Source.GateBatchVersion, Target: review.Source.Blueprint.Candidate.Target}}
			request.Development.ExpectedVersion--
			if _, err := application.Control(ctx, "approve_blueprint", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("stale approval retried", err)
			}
			request.Development.ExpectedVersion++
			if _, err := application.Control(ctx, "approve_blueprint", request, api.Principal{Actor: "owner"}); err != nil {
				t.Fatal(err)
			}
			view, err = service.InspectRun(ctx, run.ID, "owner")
			if err != nil || view.Run.Status != domain.RunActive || view.Run.PlanRevision != run.PlanRevision+1 || view.ActivationBlock != nil || planner.calls != expectedCalls+1 {
				t.Fatal("explicit approval not activated", view, planner.calls, err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 3 {
				t.Fatal("preparation issued work", attempts, err)
			}
		})
	}
}
