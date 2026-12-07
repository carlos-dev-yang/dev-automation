//go:build darwin

package planning_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/localexec"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"path/filepath"
	"testing"
	"time"
)

func TestDispatcherRestoresAllocatedInquiryAndFinalizesWithoutManualStageCalls(t *testing.T) {
	compiler, evidence, run, cap, _ := fixture(t)
	ctx := context.Background()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(state, kernel.WithExecutionInputs(compiler), kernel.WithEvidence(evidence))
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlan(ctx, run.ID, "owner", run.Version, plan); err != nil {
		t.Fatal(err)
	}
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	executor, err := localexec.Open(t.TempDir(), cliFixtureProcess{manager, "answer"}, nil, evidence, localexec.Config{Executable: "/registered/codex", Version: cap.Version, Models: cap.Models, Efforts: cap.Efforts})
	if err != nil {
		t.Fatal(err)
	}
	defer executor.Close()
	drivers := kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, executor), Candidate: kernel.NewCandidateDriver(svc, candidate.New(evidence, nil, nil)), Finalization: kernel.NewFinalizationDriver(svc, executor)}
	first := kernel.NewRunDriver(svc, drivers)
	if _, err := first.Advance(ctx, run.ID, true); err != nil {
		t.Fatal(err)
	} // crash after claim, before spawn
	before, err := state.Attempts(ctx, run.ID)
	if err != nil || len(before) != 1 || before[0].Status != domain.AttemptAllocated {
		t.Fatalf("no durable claim: %+v %v", before, err)
	}
	restarted := kernel.NewRunDriver(kernel.New(state, kernel.WithExecutionInputs(compiler), kernel.WithEvidence(evidence)), drivers)
	finished := make(chan struct{}, 1)
	failures := make(chan error, 16)
	d, err := kernel.NewDispatcher(state, kernel.DispatchConfig{PollInterval: 5 * time.Millisecond, Concurrency: 2, PageSize: 10, OnError: func(_ domain.RunID, err error) { failures <- err }}, func(ctx context.Context, id domain.RunID, recovering bool) (bool, error) {
		done, err := restarted.Advance(ctx, id, recovering)
		if done && err == nil {
			finished <- struct{}{}
		}
		return done, err
	})
	if err != nil {
		t.Fatal(err)
	}
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	joined := make(chan error, 1)
	go func() { joined <- d.Run(work) }()
	select {
	case <-finished:
	case err := <-failures:
		cancel()
		<-joined
		t.Fatal(err)
	case <-work.Done():
		cancel()
		<-joined
		t.Fatal("dispatcher did not complete", work.Err())
	}
	cancel()
	if err := <-joined; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 || attempts[0].ID != before[0].ID {
		t.Fatal("restart respawned allocation", err)
	}
	final, err := state.ReadFinalization(ctx, run.ID)
	if err != nil || final.Status != "complete" {
		t.Fatalf("cleanup lost: %+v %v", final, err)
	}
	budget, err := state.ReadBudget(ctx, run.ID)
	if err != nil || budget.Spent != 1 || budget.Reserved != 0 {
		t.Fatalf("budget: %+v %v", budget, err)
	}
	ids, err := state.DispatchRuns(ctx, "", 10)
	if err != nil || len(ids) != 0 {
		t.Fatalf("completed Run still scheduled: %v %v", ids, err)
	}
}
