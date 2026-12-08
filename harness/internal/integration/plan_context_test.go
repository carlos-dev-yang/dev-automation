package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/artifactcheck"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestAcceptedFrameSuppliesFixedBodyToBlueprintInput(t *testing.T) { acceptedDevelopmentPlanning(t) }

func acceptedDevelopmentPlanning(t *testing.T, options ...string) (*sqlite.Store, *kernel.Service, domain.Run, *evidencefs.Store, domain.EvaluationBatch) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	fs, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	spec := artifactcheck.FrameSpec()
	full := domain.CheckSpec{ID: "full", Version: "1", Command: "go", DefinitionHash: "approved", Required: true, TimeoutMillis: 1000}
	specs := []domain.StepSpec{{Name: "frame", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{spec}}, {Name: "blueprint", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{artifactcheck.BlueprintSpec()}}, {Name: "gate0", Kind: domain.StepGate, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a"}}}
	state, _, run := plannedRunWithSteps(t, specs, func(run domain.Run, plan *domain.Plan) {
		plan.Workflow = "dev-feature"
		plan.Phase = "planning"
		plan.Snapshot = evidence(t, fs, "fixed planning snapshot")
		plan.InputRef = plan.Snapshot.ID
		plan.ContractHash = plan.Snapshot.ID
		plan.BlueprintBoundary = &domain.BlueprintBoundary{RunID: run.ID, PlanRevision: run.PlanRevision, Paths: []string{"a.go"}, Checks: []domain.CheckSpec{full}, MaxRecoveryAttempts: 1}
		if slices.Contains(options, "recovery") {
			plan.BlueprintBoundary.MaxRecoveryAttempts = 3
		}
	})
	inputs := &progressInputs{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithExecutionInputs(inputs))
	frame := domain.Frame{SchemaVersion: "frame-v1", RunID: run.ID, PlanRevision: run.PlanRevision, Goals: []string{"build a"}, AcceptanceCriteria: []string{"a satisfies input/output case"}, Constraints: []string{}, UnresolvedDecisions: []string{}}
	raw, err := domain.EncodeStrict(frame)
	if err != nil {
		t.Fatal(err)
	}
	body := evidence(t, fs, string(raw))
	envelope := evidence(t, fs, "frame envelope")
	ids, _ := state.FindActionCandidates(ctx, 10)
	outcome := "started"
	if slices.Contains(options, "unknown_start") {
		outcome = "unknown"
	}
	producer := finishWorkerWithOutcome(t, state, svc, ids[0], false, outcome, envelope)
	target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}
	if err := svc.CaptureCandidate(ctx, producer.ID, domain.CandidateObservation{Body: body, Target: target, Manifest: envelope, Report: envelope, OwnershipKnown: true}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	checks := kernel.NewCheckDriver(svc, nil, kernel.WithArtifactChecks(artifactcheck.New(fs)))
	if err := checks.Execute(ctx, batch.ID, spec.ID); err != nil {
		t.Fatal(err)
	}
	if err := kernel.NewVerificationDriver(svc, checks, nil).Advance(ctx, batch.ID); err != nil {
		t.Fatal(err)
	}
	accepted, err := state.ReadCandidate(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AdvancePlan(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	ids, _ = state.FindActionCandidates(ctx, 10)
	if err := os.Remove(filepath.Join(root, "objects", body.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, ids[0]); err == nil {
		t.Fatal("missing Frame body issued blueprint worker")
	}
	evidence(t, fs, string(raw))
	second := finishWorker(t, state, svc, ids[0], false, envelope)
	if len(inputs.scopes) != 2 || inputs.scopes[0].PlanningContext != nil {
		t.Fatal(inputs.scopes)
	}
	got := inputs.scopes[1].PlanningContext
	if got == nil || got.Body != body || !reflect.DeepEqual(got.Candidate, accepted) {
		t.Fatal("accepted Frame context missing", got)
	}
	other := inputs.scopes[1]
	other.PlanningContext = &domain.PlanningContext{Candidate: accepted, Body: envelope}
	if inputs.scopes[1].SameAuthority(other) {
		t.Fatal("changed planning body retained claim authority")
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 2 {
		t.Fatal("Frame check allocated AI or failed evidence spent budget", attempts, err)
	}
	blueprint := domain.Blueprint{SchemaVersion: "blueprint-v1", RunID: run.ID, PlanRevision: run.PlanRevision, Goals: []string{"build a"}, NonGoals: []string{}, AcceptanceRequirements: []domain.BlueprintRequirement{{ID: "VR-1", Expectation: "a satisfies input/output case", EvidenceKind: "review"}}, Slices: []domain.BlueprintSlice{{ID: "a", Goal: "build a", Paths: []string{"a.go"}, DependsOn: []string{}, VRIDs: []string{"VR-1"}, DoneConditions: []domain.BlueprintCondition{{VRID: "VR-1", Expectation: "a satisfies input/output case", Checks: []string{}}}, FastChecks: []string{}}}, CheckpointGroups: []domain.BlueprintCheckpoint{}, FullChecks: []string{"full"}, FinalReviewScope: []string{"VR-1"}, UnresolvedDecisions: []string{}}
	if slices.Contains(options, "recovery") {
		blueprint.RecoveryAttempts = 2
	}
	proposalRaw, err := domain.EncodeStrict(blueprint)
	if err != nil {
		t.Fatal(err)
	}
	proposal := evidence(t, fs, string(proposalRaw))
	observed := domain.CandidateObservation{Body: proposal, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: proposal.ID, ContentHash: proposal.Hash}}, Manifest: envelope, Report: envelope, OwnershipKnown: true}
	if err := svc.CaptureCandidate(ctx, second.ID, observed); err == nil {
		t.Fatal("planning input context omitted at capture")
	}
	observed.PlanningContext = got
	if err := svc.CaptureCandidate(ctx, second.ID, observed); err != nil {
		t.Fatal(err)
	}
	blueprintBatch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := checks.Execute(ctx, blueprintBatch.ID, artifactcheck.BlueprintSpec().ID); err != nil {
		t.Fatal(err)
	}
	verifier := kernel.NewVerificationDriver(svc, checks, nil)
	if err := verifier.Advance(ctx, blueprintBatch.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.AdvancePlan(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	ids, _ = state.FindActionCandidates(ctx, 10)
	changedBeforeGate := accepted
	changedBeforeGate.Report = proposal
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, changedBeforeGate) }); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginVerification(ctx, ids[0]); err == nil {
		t.Fatal("Gate 0 adopted a Frame different from the Blueprint input")
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, accepted) }); err != nil {
		t.Fatal(err)
	}
	gate, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if !gate.PlanningContext.Equal(got) {
		t.Fatal("Gate 0 did not freeze the accepted Frame", gate)
	}
	if err := os.Remove(filepath.Join(root, "objects", body.Hash)); err != nil {
		t.Fatal(err)
	}
	if err := verifier.Advance(ctx, gate.ID); err == nil {
		t.Fatal("missing Frame issued Gate 0 evaluator")
	}
	blocked, _ := state.ReadBatch(ctx, gate.ID)
	if len(blocked.Members) != 0 {
		t.Fatal("missing evidence spent model calls", blocked)
	}
	evidence(t, fs, string(raw))
	if err := verifier.Advance(ctx, gate.ID); err != nil {
		t.Fatal(err)
	}
	review := inputs.scopes[len(inputs.scopes)-1]
	if review.Purpose != "evaluate" || !review.PlanningContext.Equal(got) || !review.Candidate.Target.Equal(observed.Target) {
		t.Fatal("review lost Frame or Blueprint", review)
	}
	gate, _ = state.ReadBatch(ctx, gate.ID)
	public := envelope
	if slices.Contains(options, "extra_review_evidence") {
		public = evidence(t, fs, "separate Gate 0 review evidence")
		if err := svc.RegisterEvidence(ctx, public); err != nil {
			t.Fatal(err)
		}
	}
	collectArtifactReviewer(t, state, svc, fs, gate, public)
	changedFrame := accepted
	changedFrame.Report = proposal
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, changedFrame) }); err != nil {
		t.Fatal(err)
	}
	if err := verifier.Advance(ctx, gate.ID); err == nil {
		t.Fatal("Frame provenance changed after review but gate passed")
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, accepted) }); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "objects", body.Hash)); err != nil {
		t.Fatal(err)
	}
	if err := verifier.Advance(ctx, gate.ID); err == nil {
		t.Fatal("Gate 0 accepted missing Frame after review")
	}
	evidence(t, fs, string(raw))
	if err := verifier.Advance(ctx, gate.ID); err != nil {
		t.Fatal(err)
	}
	gate, _ = state.ReadBatch(ctx, gate.ID)
	if gate.Status != "finished" || gate.Result.Result != domain.Pass {
		t.Fatal(gate)
	}
	attempts, err = state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 3 {
		t.Fatal("gate created a worker or missing evidence spent attempts", attempts, err)
	}
	return state, svc, run, fs, gate

}
