package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"testing"
)

type capturedCheck struct {
	passCheck
	state      ports.StateStore
	registered bool
}

func (c *capturedCheck) DescribeCheckCapture(r domain.CheckExecution) (domain.CheckCapture, error) {
	return domain.CheckCapture{BatchID: r.BatchID, CheckID: r.Spec.ID, OperationKey: r.OperationKey}, nil
}
func (c *capturedCheck) Execute(ctx context.Context, r domain.CheckExecution) (domain.CheckResult, error) {
	resource, err := c.state.ReadResource(ctx, "check:"+r.OperationKey)
	if err != nil {
		return domain.CheckResult{}, err
	}
	c.registered = resource.Check != nil && resource.Check.OperationKey == r.OperationKey && resource.OwnerRunID == r.Resource.OwnerRunID
	return c.passCheck.Execute(ctx, r)
}

type checkCleaner struct{ calls int }

func (c *checkCleaner) RemoveRuntime(_ context.Context, r domain.RuntimeCleanup) error {
	if r.Resource.Kind != "check_capture" || r.Check == nil || r.Output != r.Check.Output {
		return domain.ErrConflict
	}
	c.calls++
	return nil
}
func (c *checkCleaner) ObserveRuntimeRemoved(ctx context.Context, r domain.RuntimeCleanup) error {
	return c.RemoveRuntime(ctx, r)
}

func TestManagedCheckOwnsCaptureBeforeSpawnAndCleansAfterTerminal(t *testing.T) {
	ctx := context.Background()
	state, svc, run, batch, ref := checkFixture(t)
	checker := &capturedCheck{passCheck: passCheck{ref: ref}, state: state}
	if err := kernel.NewCheckDriver(svc, checker).Execute(ctx, batch.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if !checker.registered {
		t.Fatal("process executed without durable capture ownership")
	}
	cleaner := &checkCleaner{}
	finalizer := kernel.NewFinalizationDriver(svc, cleaner)
	if _, err := finalizer.Advance(ctx, run.ID); err == nil || cleaner.calls != 0 {
		t.Fatal("cleanup ran before terminal", err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := finalizer.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	resource, err := state.ReadResource(ctx, "check:"+batch.ID+":test")
	if err != nil || resource.State != "removed" || cleaner.calls != 1 {
		t.Fatal(resource, cleaner, err)
	}
	if _, err := finalizer.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if cleaner.calls != 1 {
		t.Fatal("cleanup reissued", cleaner)
	}
}
