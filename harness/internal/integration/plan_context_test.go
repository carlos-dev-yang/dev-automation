package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/artifactcheck"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAcceptedFrameSuppliesFixedBodyToBlueprintInput(t *testing.T) {
	ctx := context.Background()
	spec := artifactcheck.FrameSpec()
	specs := []domain.StepSpec{{Name: "frame", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{spec}}, {Name: "blueprint", Kind: domain.StepPlan, Role: "planner", WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{artifactcheck.BlueprintSpec()}}}
	state, _, run := plannedRunWithSteps(t, specs, func(run domain.Run, plan *domain.Plan) {
		plan.Workflow = "dev-feature"
		plan.Phase = "planning"
		plan.BlueprintBoundary = &domain.BlueprintBoundary{RunID: run.ID, PlanRevision: run.PlanRevision, Paths: []string{"a.go"}, Checks: []domain.CheckSpec{}, MaxRecoveryAttempts: 1}
	})
	root := t.TempDir()
	fs, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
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
	producer := finishWorker(t, state, svc, ids[0], false, envelope)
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
	proposal := evidence(t, fs, "blueprint proposal")
	observed := domain.CandidateObservation{Body: proposal, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: proposal.ID, ContentHash: proposal.Hash}}, Manifest: envelope, Report: envelope, OwnershipKnown: true}
	if err := svc.CaptureCandidate(ctx, second.ID, observed); err == nil {
		t.Fatal("planning input context omitted at capture")
	}
	observed.PlanningContext = got
	if err := svc.CaptureCandidate(ctx, second.ID, observed); err != nil {
		t.Fatal(err)
	}

}
