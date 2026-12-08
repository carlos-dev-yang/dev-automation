//go:build darwin

package workspace_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/preservation"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// Terminal/recovery ledgers are seeded preconditions; Git commits, bundle export,
// independent restoration and worktree removal are real temporary operations.
func TestRecoveryFinalizationPreservesParentProgressAndFailedBaseline(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "complete_history", true: "missing_parent"}[missing], func(t *testing.T) { checkRecoveryFinalization(t, missing) })
	}
}
func checkRecoveryFinalization(t *testing.T, missing bool) {
	t.Helper()
	provider, git, repo := fixture(t)
	ctx := context.Background()
	resource := resource(t, provider, git, repo, "recovered-run")
	if _, err := provider.Create(ctx, resource); err != nil {
		t.Fatal(err)
	}
	resource.State = "present"
	runner, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	objects := []string{resource.Worktree.BaseOID}
	for _, name := range []string{"accepted-a", "failed-b", "repair"} {
		out, err := runner.Run(ctx, process.Spec{OperationKey: name, Executable: "/usr/bin/git", Args: []string{"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", name}, CWD: resource.Worktree.Path, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
		if err != nil || !out.ExitKnown || out.ExitCode != 0 {
			t.Fatal(out, err)
		}
		snapshot, err := git.Snapshot(ctx, resource.Worktree.Path)
		if err != nil {
			t.Fatal(err)
		}
		objects = append(objects, snapshot.OID)
	}
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	ref := preservationEvidence(t, fs, "terminal and history evidence")
	parentRef := preservationEvidence(t, fs, "parent execution snapshot")
	nextRef := preservationEvidence(t, fs, "recovery execution snapshot")
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		return seedRecoveryPreservation(ctx, tx, resource, objects, ref, parentRef, nextRef)
	}); err != nil {
		t.Fatal(err)
	}
	archive, err := preservation.Open(t.TempDir(), git, provider, fs)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	preserver := &failingPreserver{ResultPreserver: archive}
	var persistence ports.StateStore = state
	if missing {
		persistence = missingRecoveryParentStore{state}
	}
	svc := kernel.New(persistence, kernel.WithEvidence(fs))
	finalizer := kernel.NewFinalizationDriver(svc, nil, kernel.WithResultPreservation(preserver, provider))
	if missing {
		if _, err := finalizer.Advance(ctx, resource.OwnerRunID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("missing history not blocked", err)
		}
		if preserver.calls != 0 {
			t.Fatal("incomplete history reached export", preserver.calls)
		}
		if _, err := provider.Inspect(ctx, resource); err != nil {
			t.Fatal("missing history deleted source", err)
		}
		current, err := state.ReadResource(ctx, resource.ID)
		if err != nil || current.State != "present" {
			t.Fatal("missing history retired source", current, err)
		}
		return
	}
	if _, err := finalizer.Advance(ctx, resource.OwnerRunID); err != nil {
		t.Fatal(err)
	}
	raw, err := fs.Read(ctx, preserver.result.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var manifest domain.GitArchiveManifest
	if err := domain.DecodeStrict(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	slices.Sort(objects)
	if !slices.Equal(manifest.RequiredObjects, objects) || manifest.Verification != "independent-bare-v1" {
		t.Fatal("recovery history omitted from required restoration", manifest.RequiredObjects, objects)
	}
	if _, err := finalizer.Advance(ctx, resource.OwnerRunID); err != nil {
		t.Fatal(err)
	}
	current, err := state.ReadResource(ctx, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.ObserveRemoved(ctx, current, manifest.ExpectedTip); err != nil {
		t.Fatal("preserved worktree remains", err)
	}
	if err := fs.Verify(ctx, preserver.result.Bundle); err != nil {
		t.Fatal("bundle lost during cleanup", err)
	}
}

func preservationEvidence(t *testing.T, fs *evidencefs.Store, text string) domain.ArtifactRef {
	t.Helper()
	ctx := context.Background()
	staged, err := fs.Stage(ctx, bytes.NewBufferString(text), 4096)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := fs.Finalize(ctx, staged)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func seedRecoveryPreservation(ctx context.Context, tx ports.StateTx, r domain.Resource, oids []string, ref, parentRef, nextRef domain.ArtifactRef) error {
	run := domain.Run{ID: r.OwnerRunID, Status: domain.RunDone, Version: 1, PlanRevision: 3, Request: domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "recovered", ProjectID: "p", RepoID: "r", Text: "fixture", Goal: domain.GoalValidated}}
	project := domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: r.Worktree.RepoPath, CommonDir: r.Worktree.CommonDir, StableRef: "refs/heads/main", WorkspaceRoot: filepath.Dir(filepath.Dir(r.Worktree.Path))}
	if err := tx.InsertProject(ctx, project); err != nil {
		return err
	}
	if err := tx.InsertRun(ctx, run); err != nil {
		return err
	}
	if err := tx.InsertWorkspace(ctx, domain.Workspace{ID: r.WorkspaceID, CreatedForRunID: run.ID, ProjectID: "p", RepoID: "r", Path: r.Worktree.Path, Mode: "run_worktree", Lifecycle: "active", Reservation: "free", Generation: 1}); err != nil {
		return err
	}
	if err := tx.InsertEffect(ctx, domain.Effect{ID: r.EffectID, RunID: run.ID, Kind: "prepare_workspace", Key: string(r.EffectID), State: "succeeded", Payload: "{}"}); err != nil {
		return err
	}
	if err := tx.InsertResource(ctx, r); err != nil {
		return err
	}
	for _, artifact := range []domain.ArtifactRef{ref, parentRef, nextRef} {
		if err := tx.PutArtifact(ctx, artifact); err != nil {
			return err
		}
	}
	public := func(id string) domain.PlanningContext {
		return domain.PlanningContext{Body: ref, Candidate: domain.Candidate{StepID: domain.StepID(id), AttemptID: domain.AttemptID(id), PlanRevision: 1, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}}}
	}
	source := &domain.DevelopmentSource{PlanningSnapshot: ref, Frame: public("frame"), Blueprint: public("gate0"), GateBatchID: "gate0", GateBatchVersion: 1}
	work := domain.StepSpec{Name: "slice:a", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: r.WorkspaceID, TimeoutMillis: 1000}
	second := work
	second.Name = "slice:b"
	gate := domain.StepSpec{Name: "final", Kind: domain.StepGate, Role: "gate", WorkspaceID: r.WorkspaceID, TimeoutMillis: 1000}
	parent := domain.Plan{Workflow: "dev-feature", Version: "v2.4", Phase: "execution", Development: source, BlueprintBoundary: &domain.BlueprintBoundary{RunID: run.ID, PlanRevision: 1, Paths: []string{"a.go"}, Checks: []domain.CheckSpec{}, MaxRecoveryAttempts: 2}, Snapshot: parentRef, ContractHash: parentRef.ID, InputRef: parentRef.ID, BudgetCalls: 5, GateReserve: 2, Steps: []domain.StepSpec{work, second, gate}}
	if err := parent.Validate(); err != nil {
		return err
	}
	if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: run.ID, Revision: 2, Plan: parent}); err != nil {
		return err
	}
	var failure domain.Candidate
	for i, spec := range parent.Steps {
		step := domain.Step{ID: domain.StepID(spec.Name), RunID: run.ID, PlanRevision: 2, Version: 1, Ordinal: i, Spec: spec, Status: domain.StepAccepted}
		if i == 2 {
			step.Status = domain.StepRejected
		}
		if err := tx.InsertStep(ctx, step); err != nil {
			return err
		}
		candidate := domain.Candidate{StepID: step.ID, AttemptID: "producer-b", PlanRevision: 2, Generation: 1, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: oids[2]}}, Manifest: ref, Report: ref}
		if i == 0 {
			candidate.AttemptID = "producer-a"
			candidate.Target.Commit.OID = oids[1]
		}
		if i < 2 {
			if err := insertPreservedAttempt(ctx, tx, run.ID, step, candidate, ref); err != nil {
				return err
			}
		}
		if err := tx.PutCandidate(ctx, candidate); err != nil {
			return err
		}
		failure = candidate
	}
	recovery := &domain.DevelopmentRecoverySource{ParentSnapshot: parentRef, ParentRevision: 2, Sequence: 1, OriginStep: "final", ExecutedThrough: "final", Failure: domain.GateFailure{RunID: run.ID, StepID: failure.StepID, StepName: "final", PlanRevision: 2, BatchID: "failed-batch", BatchVersion: 1, Candidate: failure, Result: domain.EvaluationResult{Result: domain.Fail}, Checks: []domain.CheckResult{}}}
	next := parent
	next.Recovery = recovery
	next.Snapshot = nextRef
	next.ContractHash = nextRef.ID
	next.InputRef = nextRef.ID
	work.Name = "recovery:final"
	next.Steps = []domain.StepSpec{work, gate}
	if err := next.Validate(); err != nil {
		return err
	}
	if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: run.ID, Revision: 3, Plan: next}); err != nil {
		return err
	}
	step := domain.Step{ID: "repair", RunID: run.ID, PlanRevision: 3, Version: 1, Spec: work, Status: domain.StepAccepted}
	if err := tx.InsertStep(ctx, step); err != nil {
		return err
	}
	candidate := domain.Candidate{StepID: step.ID, AttemptID: "repair", PlanRevision: 3, Generation: 1, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: oids[3]}}, Manifest: ref, Report: ref}
	if err := insertPreservedAttempt(ctx, tx, run.ID, step, candidate, ref); err != nil {
		return err
	}
	if err := tx.PutCandidate(ctx, candidate); err != nil {
		return err
	}
	eid := domain.EffectID("post_run_finalize:" + string(run.ID))
	if err := tx.InsertEffect(ctx, domain.Effect{ID: eid, RunID: run.ID, Kind: "post_run_finalize", Key: string(eid), State: "pending", Payload: "{}"}); err != nil {
		return err
	}
	return tx.InsertFinalization(ctx, domain.Finalization{RunID: run.ID, EffectID: eid, PolicyVersion: "local-v1", Status: "pending", Manifest: ref})
}

func insertPreservedAttempt(ctx context.Context, tx ports.StateTx, run domain.RunID, step domain.Step, candidate domain.Candidate, ref domain.ArtifactRef) error {
	a := domain.Attempt{ID: candidate.AttemptID, RunID: run, StepID: step.ID, PlanRevision: step.PlanRevision, WorkspaceID: step.Spec.WorkspaceID, Generation: 1, Status: domain.AttemptExited, Role: "worker", Purpose: "work", TokenHash: string(candidate.AttemptID), TokenRevoked: true, InputRef: ref.ID, CleanupComplete: true, OutputRef: ref.ID, TranscriptRef: ref.ID}
	if err := tx.InsertAttempt(ctx, a); err != nil {
		return err
	}
	return tx.WriteAttempt(ctx, a, domain.AttemptExited)
}

type missingRecoveryParentStore struct{ ports.StateStore }
type missingRecoveryParentTx struct{ ports.StateTx }

func (s missingRecoveryParentStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(missingRecoveryParentTx{tx}) })
}
func (t missingRecoveryParentTx) ReadPlan(ctx context.Context, id domain.RunID, revision int64) (domain.PlanRecord, error) {
	if revision == 2 {
		return domain.PlanRecord{}, domain.ErrNotFound
	}
	return t.StateTx.ReadPlan(ctx, id, revision)
}
