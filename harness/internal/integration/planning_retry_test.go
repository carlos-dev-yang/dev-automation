package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/artifactcheck"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"testing"
)

type retryPlanner struct {
	t  *testing.T
	fs *evidencefs.Store
}

func (p retryPlanner) CompilePlanningRetry(_ context.Context, run domain.Run, parent domain.Plan, source domain.PlanningRetrySource) (domain.Plan, error) {
	next := parent
	boundary := *parent.BlueprintBoundary
	boundary.PlanRevision++
	next.BlueprintBoundary = &boundary
	next.PlanningRetry = &source
	next.Snapshot = evidence(p.t, p.fs, "revision "+source.Command.CommandID)
	next.InputRef, next.ContractHash = next.Snapshot.ID, next.Snapshot.ID
	return next, nil
}
func TestPlanningRetryPreservesFailureAndBudgetAndStopsAfterThreeRevisions(t *testing.T) {
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	check := artifactcheck.FrameSpec()
	specs := []domain.StepSpec{{Name: "frame", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}}, {Name: "blueprint", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{artifactcheck.BlueprintSpec()}}, {Name: "gate0", Kind: domain.StepGate, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a"}}}
	state, _, run := plannedRunWithSteps(t, specs, func(r domain.Run, p *domain.Plan) {
		p.Workflow = "dev-feature"
		p.Phase = "planning"
		p.BudgetCalls = 12
		p.Snapshot = evidence(t, fs, "initial planning")
		p.InputRef, p.ContractHash = p.Snapshot.ID, p.Snapshot.ID
		p.BlueprintBoundary = &domain.BlueprintBoundary{RunID: r.ID, PlanRevision: 1, Paths: []string{"main.go"}, Checks: []domain.CheckSpec{{ID: "full", Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "approved"}}}
	})
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithPlanningRetries(retryPlanner{t, fs}))
	for attempt := 0; attempt < 4; attempt++ {
		var step domain.Step
		if err := state.Transact(ctx, func(tx ports.StateTx) error {
			steps, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
			if err != nil {
				return err
			}
			step = steps[0]
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		body := evidence(t, fs, "{}")
		report := evidence(t, fs, "malformed frame result")
		worker := finishWorker(t, state, svc, step.ID, false, report)
		if err := svc.CaptureCandidate(ctx, worker.ID, domain.CandidateObservation{OwnershipKnown: true, Body: body, Manifest: report, Report: report, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}}); err != nil {
			t.Fatal(err)
		}
		batch, err := svc.BeginVerification(ctx, step.ID)
		if err != nil {
			t.Fatal(err)
		}
		checker := kernel.NewCheckDriver(svc, nil, kernel.WithArtifactChecks(artifactcheck.New(fs)))
		if err := checker.Execute(ctx, batch.ID, check.ID); err != nil {
			t.Fatal(err)
		}
		if err := kernel.NewVerificationDriver(svc, checker, nil).Advance(ctx, batch.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.WaitForVerificationDecision(ctx, step.ID); err != nil {
			t.Fatal(err)
		}
		run, err = state.ReadRun(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if attempt == 0 {
			// A revision change between the old separate status reads used to
			// produce conflict. A coherent read must begin in the transaction.
			interleaved := &beforeInspectionStore{StateStore: state, before: func() error {
				return state.Transact(ctx, func(tx ports.StateTx) error { return tx.CASRun(ctx, run, run.Version) })
			}}
			inspected, err := testService(interleaved, kernel.WithEvidence(fs)).InspectRun(ctx, run.ID, "owner")
			if err != nil || inspected.GateFailure == nil || inspected.GateFailure.BatchID != batch.ID || inspected.Run.Version != run.Version+1 {
				t.Fatal("status split across revisions", inspected, err)
			}
			run = inspected.Run
		}
		before, err := state.ReadBudget(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		command := domain.PlanningRetryCommand{CommandID: string(step.ID), ExpectedVersion: run.Version, StepID: step.ID, Reason: "correct failed frame"}
		record, err := svc.RetryPlanning(ctx, run.ID, "owner", command)
		if attempt == 3 {
			if !errors.Is(err, domain.ErrRecoveryExhausted) {
				t.Fatal("unbounded planning", err)
			}
			current, readErr := state.ReadRun(ctx, run.ID)
			if readErr != nil || current.Status != domain.RunWaiting || current.PlanRevision != 4 {
				t.Fatal(current, readErr)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		after, err := state.ReadBudget(ctx, run.ID)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatal("budget reset", before, after, err)
		}
		repeated, err := svc.RetryPlanning(ctx, run.ID, "owner", command)
		if err != nil || !reflect.DeepEqual(record, repeated) {
			t.Fatal("retry replay", err)
		}
		run, err = state.ReadRun(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if record.Plan.PlanningRetry == nil || record.Plan.PlanningRetry.Failure.BatchID != batch.ID || run.PlanRevision != int64(attempt+2) {
			t.Fatal("lost failure history", record, run)
		}
	}
}

type beforeInspectionStore struct {
	ports.StateStore
	before func() error
}

func (s *beforeInspectionStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	if before := s.before; before != nil {
		s.before = nil
		if err := before(); err != nil {
			return err
		}
	}
	return s.StateStore.Transact(ctx, fn)
}
