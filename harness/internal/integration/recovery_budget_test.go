package integration_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// This fixture seeds recovery revisions/history through the persistence port.
// It tests real SQLite Claim accounting, not yet the recovery activation path.
func TestRecoveryClaimsCountIssuedWorkAcrossRevisionsAndRestarts(t *testing.T) {
	for _, scenario := range []string{"first", "one_remaining", "evaluation_only", "same_revision", "previous_revision", "not_started", "missing_blueprint"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			state, initial, run, fs, gate := acceptedDevelopmentPlanning(t, "recovery")
			run, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = initial.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 20, Reason: "execute and recover"}); err != nil {
				t.Fatal(err)
			}
			run, err = state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "within_scope"}))
			_, err = service.ActivateDevelopment(ctx, run.ID, "", domain.DevelopmentCommand{CommandID: "activate", ExpectedVersion: run.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: gate.Target})
			if err != nil {
				t.Fatal(err)
			}
			var plan domain.Plan
			var repair domain.Step
			err = state.Transact(ctx, func(tx ports.StateTx) error {
				r, err := tx.ReadRun(ctx, run.ID)
				if err != nil {
					return err
				}
				parent, err := tx.ReadPlan(ctx, run.ID, r.PlanRevision)
				if err != nil {
					return err
				}
				ref := parent.Plan.Snapshot
				plan = parent.Plan
				plan.Steps = append([]domain.StepSpec(nil), plan.Steps...)
				plan.Steps[0].Name = "recovery:final"
				plan.Recovery = &domain.DevelopmentRecoverySource{ParentSnapshot: ref, ParentRevision: 2, Sequence: 1, OriginStep: "final", ExecutedThrough: "final", Failure: domain.GateFailure{RunID: r.ID, StepID: "failed", StepName: "final", PlanRevision: 2, BatchID: "failed", BatchVersion: 1, Candidate: domain.Candidate{StepID: "failed", AttemptID: "producer", PlanRevision: 2, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "failed"}}}, Result: domain.EvaluationResult{Result: domain.Fail}, Checks: []domain.CheckResult{}}}
				if err := plan.Validate(); err != nil {
					return err
				}
				if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: r.ID, Revision: 3, Plan: plan}); err != nil {
					return err
				}
				repair = domain.Step{ID: "repair-3", RunID: r.ID, PlanRevision: 3, Version: 1, Spec: plan.Steps[0], Status: domain.StepReady, NextPurpose: "work"}
				if err := tx.InsertStep(ctx, repair); err != nil {
					return err
				}
				history := scenario == "one_remaining" || scenario == "same_revision" || scenario == "previous_revision" || scenario == "not_started" || scenario == "evaluation_only"
				if history {
					n := 2
					if scenario == "one_remaining" {
						n = 1
					}
					for i := range n {
						a := domain.Attempt{ID: domain.AttemptID(fmt.Sprintf("old-repair-%d", i)), RunID: r.ID, StepID: repair.ID, PlanRevision: 3, WorkspaceID: "w", Generation: 1, Status: domain.AttemptExited, CleanupComplete: true, Role: "worker", Purpose: "work", InputRef: ref.ID, TokenHash: fmt.Sprintf("old-token-%d", i), Mutable: true, StartOutcome: "unknown"}
						if i == 1 {
							a.Purpose = "submission_finalize"
						}
						if scenario == "not_started" {
							a.StartOutcome = "not_started"
						}
						if scenario == "evaluation_only" {
							a.BatchID = fmt.Sprintf("old-evaluation-%d", i)
							a.Mutable = false
							a.Purpose = "evaluate"
						}
						if err := tx.InsertAttempt(ctx, a); err != nil {
							return err
						}
						if err := tx.WriteAttempt(ctx, a, a.Status); err != nil {
							return err
						}
					}
				}
				r.PlanRevision = 3
				if scenario == "previous_revision" {
					recovery := *plan.Recovery
					recovery.ParentRevision = 3
					recovery.Sequence = 2
					recovery.Failure.PlanRevision = 3
					recovery.Failure.Candidate.PlanRevision = 3
					plan.Recovery = &recovery
					if err := plan.Validate(); err != nil {
						return err
					}
					if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: r.ID, Revision: 4, Plan: plan}); err != nil {
						return err
					}
					repair.ID = "repair-4"
					repair.PlanRevision = 4
					if err := tx.InsertStep(ctx, repair); err != nil {
						return err
					}
					r.PlanRevision = 4
				}
				return tx.CASRun(ctx, r, r.Version)
			})
			if err != nil {
				t.Fatal(err)
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			oldAttempts, err := state.Attempts(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			var e ports.EvidenceStore = fs
			if scenario == "missing_blueprint" {
				e = missingDevelopmentEvidence{fs, plan.Development.Blueprint.Body.ID}
			}
			// Reconstruct the service: a process-local counter cannot enforce this cap.
			service = testService(state, kernel.WithEvidence(e))
			claim, err := service.Claim(ctx, repair.ID)
			denied := scenario != "first" && scenario != "one_remaining" && scenario != "evaluation_only"
			if denied {
				want := domain.ErrRecoveryExhausted
				if scenario == "missing_blueprint" {
					want = domain.ErrEvidenceUnavailable
				}
				if !errors.Is(err, want) {
					t.Fatal("repair issuance bypassed pinned limit/evidence", scenario, claim, err)
				}
				after, e := state.ReadBudget(ctx, run.ID)
				if e != nil || after != before {
					t.Fatal("rejected claim changed calls", after, e)
				}
				attempts, e := state.Attempts(ctx, run.ID)
				if e != nil || !reflect.DeepEqual(attempts, oldAttempts) {
					t.Fatal("rejected claim allocated attempt", attempts, e)
				}
				if e := state.Transact(ctx, func(tx ports.StateTx) error {
					current, e := tx.ReadStep(ctx, repair.ID)
					if e == nil && !reflect.DeepEqual(current, repair) {
						t.Fatal("denied claim changed ready step", current)
					}
					return e
				}); e != nil {
					t.Fatal(e)
				}

				if scenario == "same_revision" {
					service = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{t: t, fs: fs, mode: "within_scope"}), kernel.WithDevelopmentRecovery(&automaticRecoveryPlannerFixture{}, &targetInspection{}))
					for range 3 {
						if _, err := developmentCoordinator(service).Advance(ctx, run.ID, true); err != nil {
							t.Fatal("exhausted repair kept polling Claim", err)
						}
					}
					waiting, err := state.ReadRun(ctx, run.ID)
					if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "recovery_limit" {
						t.Fatal("repair cap not visible as bounded wait", waiting, err)
					}
					if _, err := service.ResumeBudgetRun(ctx, run.ID, "owner", waiting.Version); !errors.Is(err, domain.ErrConflict) {
						t.Fatal("budget resume bypassed repair cap", err)
					}
					if err := service.RetryDevelopmentRecovery(ctx, run.ID, "owner", waiting.Version); !errors.Is(err, domain.ErrConflict) {
						t.Fatal("preparation retry bypassed repair cap", err)
					}
					actual, err := state.Attempts(ctx, run.ID)
					if err != nil || !reflect.DeepEqual(actual, oldAttempts) {
						t.Fatal("cap wait allocated attempt", actual, err)
					}
				}
			} else {
				if err != nil || claim.Step.ID != repair.ID || claim.Attempt.PlanRevision != repair.PlanRevision {
					t.Fatal("available repair not issued", claim, err)
				}
				after, e := state.ReadBudget(ctx, run.ID)
				if e != nil || after.Reserved != before.Reserved+1 {
					t.Fatal("repair call not reserved", after, e)
				}
			}
		})
	}
}
