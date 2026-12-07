package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// The coordinator persists a real allocation failure. No SetStatus shortcut is
// used to create the resumable wait, and no evaluator/check history is restarted.
func TestBudgetResumeKeepsWorkAndRequiresEntireNextAllocation(t *testing.T) {
	for _, gate := range []bool{false, true} {
		t.Run(map[bool]string{false: "worker", true: "evaluators"}[gate], func(t *testing.T) {
			ctx := context.Background()
			state, _, run := plannedRun(t)
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			seedOwnedResource(t, state, run)
			ids, _ := state.FindActionCandidates(ctx, 10)
			target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "head"}}
			ref := evidence(t, fs, "preserved worker result")
			var batch domain.EvaluationBatch
			if gate {
				worker := finishWorker(t, state, svc, ids[0], false, ref)
				if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
					t.Fatal(err)
				}
				batch, err = svc.BeginVerification(ctx, ids[0])
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				return tx.WriteModelTimeBudget(ctx, run.ID, domain.Budget{Limit: 3000, Spent: 2500, GateReserve: 1000})
			}); err != nil {
				t.Fatal(err)
			}
			verification := kernel.NewVerificationDriver(svc, nil, &targetInspection{target: target})
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: verification})
			if _, err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal(err)
			}
			paused, err := state.ReadRun(ctx, run.ID)
			if err != nil || paused.Status != domain.RunWaiting || paused.WaitReason != "budget" {
				t.Fatal(paused, err)
			}
			budget, err := svc.ReadRunBudget(ctx, run.ID, "owner")
			if err != nil || budget.Wait == nil || budget.Wait.Demand.Calls != map[bool]int64{false: 1, true: 2}[gate] || budget.Wait.Demand.ModelTimeMillis != map[bool]int64{false: 1000, true: 2000}[gate] {
				t.Fatal("missing durable resume predicate", budget, err)
			}
			if _, err := svc.ResumeBudgetRun(ctx, run.ID, "foreign", paused.Version); !errors.Is(err, domain.ErrUnauthorized) {
				t.Fatal(err)
			}
			if _, err := svc.ResumeBudgetRun(ctx, run.ID, "owner", paused.Version); !errors.Is(err, domain.ErrBudgetExhausted) {
				t.Fatal("unfunded resume", err)
			}
			// Enough for only one evaluator, or worker alone without its gate reserve.
			grant, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "small", ExpectedVersion: paused.Version, AdditionalModelTimeMillis: 500, Reason: "partial funding"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.ResumeBudgetRun(ctx, run.ID, "owner", grant.Version); !errors.Is(err, domain.ErrBudgetExhausted) {
				t.Fatal("partial funding resumed", err)
			}
			grant, err = svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "enough", ExpectedVersion: grant.Version, AdditionalModelTimeMillis: 1000, Reason: "fund entire allocation"})
			if err != nil {
				t.Fatal(err)
			}
			recovered := testService(state, kernel.WithEvidence(fs))
			active, err := recovered.ResumeBudgetRun(ctx, run.ID, "owner", grant.Version)
			if err != nil || active.Status != domain.RunActive || active.ID != run.ID || active.PlanRevision != run.PlanRevision {
				t.Fatal(active, err)
			}
			if _, err := recovered.ResumeBudgetRun(ctx, run.ID, "owner", grant.Version); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("stale resume", err)
			}
			if gate {
				current, err := state.ReadBatch(ctx, batch.ID)
				if err != nil || current.Version != batch.Version || current.Target.Commit.OID != "head" || len(current.Members) != 0 {
					t.Fatal("resume erased batch", current, err)
				}
				allocated, err := recovered.AllocateEvaluators(ctx, batch.ID)
				if err != nil || len(allocated) != 2 {
					t.Fatal(allocated, err)
				}
			} else {
				if _, err := recovered.Claim(ctx, ids[0]); err != nil {
					t.Fatal("resume did not restore claim", err)
				}
			}
			b, err := recovered.ReadRunBudget(ctx, run.ID, "owner")
			if err != nil || b.Wait != nil || b.ModelTimeMillis.Spent != 2500 || b.ModelTimeMillis.Reserved != map[bool]int64{false: 1000, true: 2000}[gate] {
				t.Fatal(b, err)
			}
		})
	}
}

func TestBudgetResumeCannotClearUnrelatedOrUnsafeWait(t *testing.T) {
	for _, scenario := range []string{"input_budget", "live_effect", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			state, svc, run := plannedRun(t)
			if scenario == "input_budget" {
				// A bundle/input-size wait has no execution-budget blocker.
				if err := state.Transact(ctx, func(tx ports.StateTx) error {
					run.Status = domain.RunWaiting
					run.WaitReason = "budget"
					return tx.CASRun(ctx, run, run.Version)
				}); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := state.Transact(ctx, func(tx ports.StateTx) error {
					return tx.WriteBudget(ctx, run.ID, domain.Budget{Limit: 5, Spent: 5, GateReserve: 2})
				}); err != nil {
					t.Fatal(err)
				}
				driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
				if _, err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			current, _ := state.ReadRun(ctx, run.ID)
			grant, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "fund", ExpectedVersion: current.Version, AdditionalCalls: 3, Reason: "fund without clearing other blockers"})
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "live_effect":
				if err := state.Transact(ctx, func(tx ports.StateTx) error {
					return tx.InsertEffect(ctx, domain.Effect{ID: "unsafe", RunID: run.ID, Kind: "prepare_workspace", Key: "unsafe", State: "executing", Payload: "{}"})
				}); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
				current, _ = state.ReadRun(ctx, run.ID)
				grant.Version = current.Version
			}
			if _, err := svc.ResumeBudgetRun(ctx, run.ID, "owner", grant.Version); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("resume bypassed blocker", err)
			}
		})
	}
}

func TestUnfundedFinalizerUsesCommonAllocationWaitAndKeepsOneAttemptLimit(t *testing.T) {
	ctx := context.Background()
	state, _, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(state, kernel.WithEvidence(fs))
	ids, _ := state.FindActionCandidates(ctx, 10)
	ref := evidence(t, fs, "dirty worker report")
	worker := finishWorker(t, state, svc, ids[0], true, ref)
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		return tx.WriteBudget(ctx, run.ID, domain.Budget{Limit: 5, Spent: 5, GateReserve: 2})
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{Dirty: true, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
	if _, err := driver.Advance(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	b, err := svc.ReadRunBudget(ctx, run.ID, "owner")
	if err != nil || b.Wait == nil {
		t.Fatal("finalizer bypassed resumable allocation", b, err)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	grant, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "finalizer", ExpectedVersion: current.Version, AdditionalCalls: 3, Reason: "one finalizer plus reserved gates"})
	if err != nil {
		t.Fatal(err)
	}
	apiService := api.NewManaged(svc, nil)
	req := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Version: grant.Version}
	if _, err := apiService.Control(ctx, "resume_budget", req, api.Principal{AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := apiService.Control(ctx, "resume_budget", req, api.Principal{Actor: "owner"}); err != nil {
		t.Fatal(err)
	}
	claim, err := svc.Claim(ctx, ids[0])
	if err != nil || claim.Attempt.Purpose != "submission_finalize" || claim.Step.FinalizationsAllocated != 1 {
		t.Fatal(claim, err)
	}
}
