package integration_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type developmentPlanner struct {
	fs       *evidencefs.Store
	t        *testing.T
	mode     string
	deferred bool
}

func (p developmentPlanner) DevelopmentApprovalMode(context.Context, domain.Run, domain.Plan) (string, error) {
	return p.mode, nil
}
func (p developmentPlanner) CompileDevelopment(_ context.Context, _ domain.Run, parent domain.Plan, source domain.DevelopmentSource) (domain.Plan, error) {
	ref := evidence(p.t, p.fs, "fixed execution proposal")
	result := parent
	result.Phase = "execution"
	result.Development = &source
	result.Snapshot = ref
	result.ContractHash = ref.ID
	result.InputRef = ref.ID
	check := parent.BlueprintBoundary.Checks[0]
	result.Steps = []domain.StepSpec{{Name: "slice:a", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}}, {Name: "final", Kind: domain.StepGate, Role: "worker", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}, RequiredRoles: []string{"a", "b"}}}
	if p.deferred {
		result.Steps[0].Checks = []domain.CheckSpec{}
		result.Steps[0].ReviewDeferred = true
	}
	return result, nil
}
func TestDevelopmentActivationPreservesCostsAndHistoryAndRequiresBoundApproval(t *testing.T) {
	for _, mode := range []string{"within_scope", "owner"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			state, svc, run, fs, gate := acceptedDevelopmentPlanning(t)
			// Capacity is separately owner-approved, not created by a new plan revision.
			run, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 5, Reason: "execute accepted blueprint"}); err != nil {
				t.Fatal(err)
			}
			run, err = state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			timeBudget := domain.Budget{Limit: 20000, Spent: 3000, Reserved: 500, GateReserve: 2000}
			if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.WriteModelTimeBudget(ctx, run.ID, timeBudget) }); err != nil {
				t.Fatal(err)
			}
			sourceCandidate, err := state.ReadCandidate(ctx, gate.StepID)
			if err != nil {
				t.Fatal(err)
			}
			command := domain.DevelopmentCommand{CommandID: "activate", ExpectedVersion: run.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: sourceCandidate.Target}
			planner := developmentPlanner{fs: fs, t: t, mode: mode}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(planner))
			actor := ""
			if mode == "owner" {
				if _, err := service.ActivateDevelopment(ctx, run.ID, "", command); !errors.Is(err, domain.ErrUnauthorized) {
					t.Fatal("owner approval inferred from PASS", err)
				}
				actor = "owner"
			}
			wrong := command
			wrong.Target = domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: sourceCandidate.Manifest.ID, ContentHash: sourceCandidate.Manifest.Hash}}
			if _, err := service.ActivateDevelopment(ctx, run.ID, actor, wrong); err == nil {
				t.Fatal("approval for another target activated")
			}
			var wg sync.WaitGroup
			responses := make([]domain.DevelopmentActivation, 2)
			failures := make([]error, 2)
			for i := range 2 {
				wg.Go(func() { responses[i], failures[i] = service.ActivateDevelopment(ctx, run.ID, actor, command) })
			}
			wg.Wait()
			for _, err := range failures {
				if err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(responses[0], responses[1]) {
				t.Fatal("concurrent approvals diverged", responses)
			}
			result := responses[0]
			after, err := state.ReadRun(ctx, run.ID)
			if err != nil || after.ID != run.ID || after.PlanRevision != run.PlanRevision+1 || after.Status != domain.RunActive || after.Version != run.Version+1 {
				t.Fatal(after, err)
			}
			calls, err := state.ReadBudget(ctx, run.ID)
			if err != nil || calls != before {
				t.Fatal("activation reset spent/reserved/granted calls", calls, before, err)
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				got, err := tx.ReadModelTimeBudget(ctx, run.ID)
				if err != nil {
					return err
				}
				if got != timeBudget {
					t.Fatal("model-time holds lost", got)
				}
				oldSteps, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
				if err != nil {
					return err
				}
				for _, step := range oldSteps {
					if step.Status != domain.StepAccepted {
						t.Fatal("history rewritten", step)
					}
				}
				steps, err := tx.ReadSteps(ctx, run.ID, after.PlanRevision)
				if err != nil {
					return err
				}
				if len(steps) != 2 || steps[0].Status != domain.StepReady || steps[1].Status != domain.StepPending {
					t.Fatal(steps)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			reconstructed := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(planner))
			replay, err := reconstructed.ActivateDevelopment(ctx, run.ID, actor, command)
			if err != nil || !reflect.DeepEqual(result, replay) {
				t.Fatal("lost durable receipt", replay, err)
			}
			changed := command
			changed.GateBatchVersion++
			if _, err := reconstructed.ActivateDevelopment(ctx, run.ID, actor, changed); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("changed replay accepted", err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 3 {
				t.Fatal("activation allocated an agent", attempts, err)
			}
		})
	}
}

type rejectingDevelopmentRecord struct{ ports.StateStore }
type rejectingDevelopmentTx struct{ ports.StateTx }

func (s rejectingDevelopmentRecord) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectingDevelopmentTx{tx}) })
}
func (rejectingDevelopmentTx) InsertDevelopmentActivation(context.Context, domain.DevelopmentActivation) error {
	return errors.New("injected approval record failure")
}

type interruptedDevelopmentPlanner struct {
	developmentPlanner
	afterCompile func()
	alterPlan    func(*domain.Plan)
}

func (p interruptedDevelopmentPlanner) CompileDevelopment(ctx context.Context, run domain.Run, parent domain.Plan, source domain.DevelopmentSource) (domain.Plan, error) {
	plan, err := p.developmentPlanner.CompileDevelopment(ctx, run, parent, source)
	if err == nil && p.alterPlan != nil {
		p.alterPlan(&plan)
	}
	if err == nil && p.afterCompile != nil {
		p.afterCompile()
	}
	return plan, err
}

type missingDevelopmentEvidence struct {
	ports.EvidenceStore
	missing string
}

func (s missingDevelopmentEvidence) Verify(ctx context.Context, ref domain.ArtifactRef) error {
	if ref.ID == s.missing {
		return domain.ErrEvidenceUnavailable
	}
	return s.EvidenceStore.Verify(ctx, ref)
}
func TestDevelopmentActivationRefusesIncompleteEvidenceAndRollsBackPartialRevision(t *testing.T) {
	for _, failure := range []string{"budget", "record", "cancel_during_compile", "gate_changed_during_compile", "missing_evidence", "unsettled_effect", "recovery_in_initial_approval"} {
		t.Run(failure, func(t *testing.T) {
			ctx := context.Background()
			state, svc, run, fs, gate := acceptedDevelopmentPlanning(t)
			run, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if failure != "budget" {
				if _, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 5, Reason: "execute accepted blueprint"}); err != nil {
					t.Fatal(err)
				}
				run, err = state.ReadRun(ctx, run.ID)
				if err != nil {
					t.Fatal(err)
				}
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			planner := interruptedDevelopmentPlanner{developmentPlanner: developmentPlanner{fs: fs, t: t, mode: "within_scope"}}
			if failure == "recovery_in_initial_approval" {
				planner.alterPlan = func(plan *domain.Plan) {
					ref := plan.Snapshot
					plan.Recovery = &domain.DevelopmentRecoverySource{ParentSnapshot: ref, ParentRevision: 2, Sequence: 1, OriginStep: "final", ExecutedThrough: "final", Failure: domain.GateFailure{RunID: run.ID, StepID: "failed-gate", StepName: "final", PlanRevision: 2, BatchID: "failed-batch", BatchVersion: 1, Candidate: domain.Candidate{StepID: "failed-gate", AttemptID: "producer", PlanRevision: 2, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "failed"}}}, Result: domain.EvaluationResult{Result: domain.Fail}, Checks: []domain.CheckResult{}}}
					if err := plan.Validate(); err != nil {
						t.Fatal("fixture must reach activation boundary", err)
					}
				}
			}
			if failure == "cancel_during_compile" {
				planner.afterCompile = func() {
					if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
						t.Fatal(err)
					}
				}
			}
			if failure == "gate_changed_during_compile" {
				planner.afterCompile = func() {
					if err := state.Transact(ctx, func(tx ports.StateTx) error {
						changed := gate
						changed.Result.Result = domain.Fail
						return tx.CASBatch(ctx, changed, gate.Version)
					}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if failure == "unsettled_effect" {
				if err := state.Transact(ctx, func(tx ports.StateTx) error {
					return tx.InsertEffect(ctx, domain.Effect{ID: "unknown-operation", RunID: run.ID, Kind: "sync", Key: "unknown-operation", State: "unknown", Payload: "{}"})
				}); err != nil {
					t.Fatal(err)
				}
			}
			var persistence ports.StateStore = state
			if failure == "record" {
				persistence = rejectingDevelopmentRecord{state}
			}
			var evidenceStore ports.EvidenceStore = fs
			if failure == "missing_evidence" {
				evidenceStore = missingDevelopmentEvidence{fs, gate.PlanningContext.Body.ID}
			}
			service := testService(persistence, kernel.WithEvidence(evidenceStore), kernel.WithDevelopmentPlanner(planner))
			command := domain.DevelopmentCommand{CommandID: "activate", ExpectedVersion: run.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: gate.Target}
			if _, err := service.ActivateDevelopment(ctx, run.ID, "", command); err == nil {
				t.Fatal("unsafe activation succeeded")
			}
			after, err := state.ReadRun(ctx, run.ID)
			if err != nil || after.PlanRevision != run.PlanRevision {
				t.Fatal("partial revision survived", after, err)
			}
			calls, err := state.ReadBudget(ctx, run.ID)
			if err != nil || calls != before {
				t.Fatal("failed activation changed calls", calls, err)
			}
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				if _, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision+1); !errors.Is(err, domain.ErrNotFound) {
					t.Fatal("partial plan survived", err)
				}
				if _, err := tx.FindDevelopmentActivation(ctx, run.ID, command.CommandID); !errors.Is(err, domain.ErrNotFound) {
					t.Fatal("partial approval survived", err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDevelopmentApprovalRechecksCitedEvidenceAndCollectedUnknownStarts(t *testing.T) {
	for _, scenario := range []string{"cited_evidence_lost", "unknown_start", "unknown_start_proof_lost"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			option := "unknown_start"
			if scenario == "cited_evidence_lost" {
				option = "extra_review_evidence"
			}
			state, svc, run, fs, gate := acceptedDevelopmentPlanning(t, option)
			run, err := state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 5, Reason: "continue accepted blueprint"}); err != nil {
				t.Fatal(err)
			}
			run, err = state.ReadRun(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			command := domain.DevelopmentCommand{CommandID: "activate", ExpectedVersion: run.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: gate.Target}
			var evidenceStore ports.EvidenceStore = fs
			if scenario == "cited_evidence_lost" {
				raw, err := fs.Read(ctx, gate.Members[0].Report)
				if err != nil {
					t.Fatal(err)
				}
				report, err := domain.ParseReport(raw)
				if err != nil {
					t.Fatal(err)
				}
				evidenceStore = missingDevelopmentEvidence{fs, report.EvidenceRefs[0]}
			}
			var inputs ports.ExecutionInputProvider = fixtureInputs{}
			if scenario == "unknown_start_proof_lost" {
				inputs = missingDevelopmentInput{}
			}
			service := testService(state, kernel.WithEvidence(evidenceStore), kernel.WithExecutionInputs(inputs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "within_scope"}))
			result, err := service.ActivateDevelopment(ctx, run.ID, "", command)
			if scenario == "unknown_start" {
				if err != nil || result.Revision != run.PlanRevision+1 {
					t.Fatal("collected unknown start permanently blocked activation", result, err)
				}
				effects, err := state.RunEffects(ctx, run.ID)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, effect := range effects {
					if effect.Kind == "start_attempt" && effect.State == "unknown" {
						found = true
					}
				}
				if !found {
					t.Fatal("historical unknown start rewritten")
				}
			} else {
				if err == nil {
					t.Fatal("lost approval evidence accepted")
				}
				current, err := state.ReadRun(ctx, run.ID)
				if err != nil || current.PlanRevision != run.PlanRevision {
					t.Fatal("lost evidence activated", current, err)
				}
			}
		})
	}
}

type missingDevelopmentInput struct{ fixtureInputs }

func (missingDevelopmentInput) Verify(context.Context, domain.ArtifactRef) error {
	return domain.ErrEvidenceUnavailable
}
