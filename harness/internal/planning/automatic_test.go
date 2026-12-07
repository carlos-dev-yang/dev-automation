//go:build darwin

package planning_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestAutomaticInquiryPlanningReusesPreparedSourceWithoutReclassificationCall(t *testing.T) {
	compiler, evidence, run, _, _ := fixture(t)
	ctx := context.Background()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(state, kernel.WithEvidence(evidence), kernel.WithExecutionInputs(compiler))
	source, pinned := preparePinnedFixture(t, ctx, state, svc, run) // branch has advanced since this source was prepared
	router, err := planning.NewRouter(compiler, "lean")
	if err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewPlanningDriver(svc, router, source)
	if err := driver.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunActive {
		t.Fatal(current, err)
	}
	var plan domain.PlanRecord
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var e error
		plan, e = tx.ReadPlan(ctx, run.ID, current.PlanRevision)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if !plan.Plan.Source.Equal(pinned) || plan.Plan.Workflow != "inquiry" || len(plan.Plan.Steps) != 1 || len(plan.Plan.Steps[0].RequiredRoles) != 0 {
		t.Fatal("planner replaced source or added evaluators", plan)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 0 {
		t.Fatal("deterministic planning consumed an AI call", attempts, err)
	}
	budget, err := state.ReadBudget(ctx, run.ID)
	if err != nil || budget.Spent != 0 || budget.Reserved != 0 {
		t.Fatal(budget, err)
	}
}
func TestUnsupportedPlanningPersistsWaitInsteadOfRetryingOrDowngradingGoal(t *testing.T) {
	compiler, evidence, run, _, _ := fixture(t)
	ctx := context.Background()
	run.Request.Goal = domain.GoalValidated
	run.InputHash = run.Request.Hash()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(state, kernel.WithEvidence(evidence), kernel.WithExecutionInputs(compiler))
	router, err := planning.NewRouter(compiler, "lean")
	if err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewPlanningDriver(svc, router, nil)
	if err := driver.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunWaiting || current.WaitReason != "unsupported_workflow" || current.Request.Goal != domain.GoalValidated {
		t.Fatal(current, err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 0 {
		t.Fatal(attempts, err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Advance(ctx, run.ID); err == nil {
		t.Fatal("planner resumed cancelled Run")
	}
}
