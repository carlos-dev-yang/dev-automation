package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestModelTimeBudgetKeepsUnknownAndAllocatesBothEvaluatorsAtomically(t *testing.T) {
	for _, scenario := range []string{"unknown", "measured", "overrun", "not_started"} {
		t.Run(scenario, func(t *testing.T) {
			known := scenario == "measured" || scenario == "overrun"
			elapsed := int64(200)
			if scenario == "overrun" {
				elapsed = 3000
			}
			state, _, run := plannedRun(t)
			ctx := context.Background()
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				return tx.WriteModelTimeBudget(ctx, run.ID, domain.Budget{Limit: 4000, GateReserve: 2000})
			}); err != nil {
				t.Fatal(err)
			}
			steps, _ := state.FindActionCandidates(ctx, 10)
			claim, err := svc.Claim(ctx, steps[0])
			if err != nil {
				t.Fatal(err)
			}
			effects, _ := state.PendingEffects(ctx, 10)
			if _, err := svc.BeginStart(ctx, effects[0].ID); err != nil {
				t.Fatal(err)
			}
			observation := domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fixture", StartIdentity: "owned"}}
			if scenario == "not_started" {
				observation = domain.StartObservation{Outcome: "not_started"}
			}
			if err := svc.RecordStart(ctx, effects[0].ID, observation); err != nil {
				t.Fatal(err)
			}
			if scenario != "not_started" {
				if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
					t.Fatal(err)
				}
			}

			ref := evidence(t, fs, "worker report and measured transcript")
			if err := svc.RegisterEvidence(ctx, ref); err != nil {
				t.Fatal(err)
			}
			result := domain.CollectedResult{CleanupComplete: true, OutputRef: ref.ID, TranscriptRef: ref.ID}
			if known {
				result.Usage = domain.ExecutionUsage{SourceKey: "process-duration-v1", ElapsedMillis: domain.KnownInt64{Known: true, Value: elapsed}}
			}
			for range 2 {
				if err := svc.RecordCollected(ctx, claim.Attempt.ID, result); err != nil {
					t.Fatal(err)
				}
			}
			var before domain.Budget
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				var err error
				before, err = tx.ReadModelTimeBudget(ctx, run.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if known && (before.Spent != elapsed || before.Reserved != 0) {
				t.Fatal("elapsed replay double counted", before)
			}
			if scenario == "unknown" && (before.Spent != 0 || before.Reserved != 1000) {
				t.Fatal("unknown duration released reservation", before)
			}
			if _, err := svc.ReadRunBudget(ctx, run.ID, "other"); !errors.Is(err, domain.ErrUnauthorized) {
				t.Fatal("foreign budget", err)
			}
			budget, err := svc.ReadRunBudget(ctx, run.ID, "owner")
			if err != nil || budget.ModelTimeMillis != before || budget.ModelTimeMode != "reserved_elapsed" {
				t.Fatal(budget, err)
			}
			if scenario == "not_started" {
				if before.Spent != 0 || before.Reserved != 0 || budget.Calls.Spent != 0 || budget.Calls.Reserved != 0 {
					t.Fatal("non-spawn consumed budget", budget)
				}
				return
			}
			if err := svc.CaptureCandidate(ctx, claim.Attempt.ID, domain.CandidateObservation{OwnershipKnown: true, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "candidate"}}, Manifest: ref, Report: ref}); err != nil {
				t.Fatal(err)
			}
			batch, err := svc.BeginVerification(ctx, steps[0])
			if err != nil {
				t.Fatal(err)
			}
			callsBefore, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			allocated, err := svc.AllocateEvaluators(ctx, batch.ID)
			if scenario != "overrun" {
				if err != nil || len(allocated) != 2 {
					t.Fatal(allocated, err)
				}
			} else {
				if !errors.Is(err, domain.ErrBudgetExhausted) {
					t.Fatal("unfunded pair allocated", allocated, err)
				}
				attempts, err := state.Attempts(ctx, run.ID)
				if err != nil || len(attempts) != 1 {
					t.Fatal("partial evaluator allocation", attempts, err)
				}
				callsAfter, err := state.ReadBudget(ctx, run.ID)
				if err != nil || callsBefore != callsAfter {
					t.Fatal("time rejection spent calls", callsAfter, err)
				}
			}
			var after domain.Budget
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				var err error
				after, err = tx.ReadModelTimeBudget(ctx, run.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if scenario == "measured" && (after.Spent != 200 || after.Reserved != 2000) {
				t.Fatal("pair reservation missing", after)
			}
			if scenario == "unknown" && (after.Spent != 0 || after.Reserved != 3000) {
				t.Fatal("pair erased unknown reservation", after)
			}
			if scenario == "overrun" && after != before {
				t.Fatal("time rejection leaked reservation", after, before)
			}
		})
	}
}
