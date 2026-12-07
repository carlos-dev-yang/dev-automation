package integration_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type progressInputs struct{ scopes []domain.InputScope }

func (p *progressInputs) Prepare(ctx context.Context, s domain.InputScope) (domain.ReadyInput, error) {
	p.scopes = append(p.scopes, s)
	return (fixtureInputs{}).Prepare(ctx, s)
}
func (*progressInputs) Verify(ctx context.Context, r domain.ArtifactRef) error {
	return (fixtureInputs{}).Verify(ctx, r)
}
func (*progressInputs) ValidatePlan(context.Context, domain.Run, domain.Plan) error { return nil }

type progressCapture struct {
	progress *domain.Candidate
	ref      domain.ArtifactRef
	seen     bool
}

func (p *progressCapture) Capture(_ context.Context, r domain.CandidateCapture) (domain.CandidateObservation, error) {
	if !reflect.DeepEqual(r.Progress, p.progress) {
		return domain.CandidateObservation{}, domain.ErrConflict
	}
	p.seen = true
	return domain.CandidateObservation{Progress: r.Progress, OwnershipKnown: true, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "second"}}, Manifest: p.ref, Report: p.ref}, nil
}
func TestAcceptedSliceProgressBindsNextInputAndCandidateCapture(t *testing.T) {
	ctx := context.Background()
	check := domain.CheckSpec{ID: "fast", Version: "1", Command: "go", TimeoutMillis: 1000, Required: true, DefinitionHash: "approved"}
	specs := []domain.StepSpec{}
	for _, name := range []string{"first", "second"} {
		specs = append(specs, domain.StepSpec{Name: name, Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, Checks: []domain.CheckSpec{check}})
	}
	state, _, run := plannedRunWithSteps(t, specs)
	root := t.TempDir()
	fs, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	inputs := &progressInputs{}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithExecutionInputs(inputs))
	seedOwnedResource(t, state, run)
	ids, _ := state.FindActionCandidates(ctx, 10)
	ref := evidence(t, fs, "slice evidence")
	first := finishWorker(t, state, svc, ids[0], false, ref)
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "first"}}
	if err := svc.CaptureCandidate(ctx, first.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Manifest: ref, Report: ref}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.BeginVerification(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginCheck(ctx, batch.ID, "fast"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordCheck(ctx, batch.ID, domain.CheckResult{ID: "fast", Target: target, DefinitionHash: check.DefinitionHash, Verdict: domain.Pass, Output: ref}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishVerification(ctx, batch.ID, target); err != nil {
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
	if err := os.Remove(filepath.Join(root, "objects", ref.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, ids[0]); err == nil {
		t.Fatal("missing accepted evidence allocated next worker")
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatal("failed progress input spent another Attempt", attempts, err)
	}
	if restored := evidence(t, fs, "slice evidence"); restored != ref {
		t.Fatal("restore changed evidence")
	}
	second := finishWorker(t, state, svc, ids[0], false, ref)
	if len(inputs.scopes) != 2 || inputs.scopes[0].Progress != nil || !reflect.DeepEqual(inputs.scopes[1].Progress, &accepted) {
		t.Fatal("accepted progress missing from next input", inputs.scopes)
	}
	collector := &progressCapture{progress: &accepted, ref: ref}
	if err := kernel.NewCandidateDriver(svc, collector).Capture(ctx, second.ID); err != nil || !collector.seen {
		t.Fatal("capture lost approved base", err)
	}
	// A changed predecessor cannot be accepted under a previously observed base.
	changed := accepted
	changed.Target = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "replacement"}}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.PutCandidate(ctx, changed) }); err != nil {
		t.Fatal(err)
	}
	if err := svc.CaptureCandidate(ctx, second.ID, domain.CandidateObservation{Progress: &accepted, OwnershipKnown: true, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "second"}}, Manifest: ref, Report: ref}); err == nil {
		t.Fatal("stale progress accepted")
	}
}
