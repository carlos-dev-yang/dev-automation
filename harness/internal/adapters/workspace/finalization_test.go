//go:build darwin

package workspace_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

type failingPreserver struct {
	ports.ResultPreserver
	fail   bool
	calls  int
	result domain.PreservedResult
}

func (p *failingPreserver) Preserve(ctx context.Context, r domain.WorktreePreservation) (domain.PreservedResult, error) {
	p.calls++
	if p.fail {
		return domain.PreservedResult{}, errors.New("evidence unavailable")
	}
	result, err := p.ResultPreserver.Preserve(ctx, r)
	p.result = result
	return result, err
}

type lostRemovalStore struct {
	ports.StateStore
	fail       bool
	failBranch bool
}

func (s *lostRemovalStore) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(lostRemovalTx{tx, s}) })
}

type lostRemovalTx struct {
	ports.StateTx
	parent *lostRemovalStore
}

func (t lostRemovalTx) CASResource(ctx context.Context, r domain.Resource, version int64) error {
	if t.parent.failBranch && r.Kind == "worktree" && r.State == "removed" {
		return errors.New("lost branch deletion DB commit")
	}
	return t.StateTx.CASResource(ctx, r, version)
}

func (t lostRemovalTx) MarkWorkspaceRemoved(ctx context.Context, id domain.WorkspaceID, owner domain.EffectID, generation int64) error {
	if t.parent.fail {
		return errors.New("lost deletion DB commit")
	}
	return t.StateTx.MarkWorkspaceRemoved(ctx, id, owner, generation)
}

// The terminal/gate ledger is the precondition here. Earlier scenarios exercise
// gate acceptance; this test exercises real Git preservation/deletion with SQLite.
func TestFinalizationPreservesBeforeDeletingAndKeepsUnmergedBranch(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		outcome domain.RunStatus
		remote  bool
	}{{"done", domain.RunDone, false}, {"cancelled", domain.RunCancelled, false}, {"failed", domain.RunFailed, false}, {"remote_done", domain.RunDone, true}} {
		outcome := scenario.outcome
		t.Run(scenario.name, func(t *testing.T) {
			provider, git, repo := fixture(t)
			ctx := context.Background()
			r := resource(t, provider, git, repo, "finalize-run")
			if _, err := provider.Create(ctx, r); err != nil {
				t.Fatal(err)
			}
			r.State = "present"
			tip := r.Worktree.BaseOID
			if scenario.remote {
				commitCleanupCandidate(t, r.Worktree.Path)
				var err error
				tip, err = git.ResolveCommit(ctx, repo, r.Worktree.Branch)
				if err != nil {
					t.Fatal(err)
				}
				contains, err := git.RefContains(ctx, repo, "refs/heads/main", tip)
				if err != nil || contains {
					t.Fatal("remote fixture candidate already in local stable", contains, err)
				}
			}
			evidence, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer evidence.Close()
			staged, err := evidence.Stage(ctx, bytes.NewBufferString("preserved terminal gate proof"), 4096)
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := evidence.Finalize(ctx, staged)
			if err != nil {
				t.Fatal(err)
			}
			state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer state.Close()
			now := time.Now()
			err = state.Transact(ctx, func(tx ports.StateTx) error {
				project := domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: r.Worktree.RepoPath, CommonDir: r.Worktree.CommonDir, StableRef: "refs/heads/main", WorkspaceRoot: filepath.Dir(filepath.Dir(r.Worktree.Path))}
				if err := tx.InsertProject(ctx, project); err != nil {
					return err
				}
				run := domain.Run{ID: r.OwnerRunID, Status: outcome, Version: 1, PlanRevision: 1, Request: domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "terminal", ProjectID: "p", RepoID: "r", Text: "fixture", Goal: domain.GoalValidated}}
				if outcome == domain.RunFailed {
					run.Version = 2
				}
				if err := tx.InsertRun(ctx, run); err != nil {
					return err
				}
				if outcome == domain.RunFailed {
					raw, e := domain.EncodeStrict(domain.Checkpoint{Intent: "archive", Version: 1})
					if e != nil {
						return e
					}
					if e := tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "checkpoint.failure_policy", EntityID: string(run.ID), Payload: string(raw), CreatedAt: 1}); e != nil {
						return e
					}
				}
				if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: run.ID, Revision: 1, Plan: domain.Plan{Workflow: "quick-code"}}); err != nil {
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
				if err := tx.PutArtifact(ctx, manifest); err != nil {
					return err
				}
				step := domain.Step{ID: "work", RunID: run.ID, PlanRevision: 1, Version: 1, Status: domain.StepAccepted, Spec: domain.StepSpec{Kind: domain.StepWork, Mutable: true, WorkspaceID: r.WorkspaceID}}
				if err := tx.InsertStep(ctx, step); err != nil {
					return err
				}
				attempt := domain.Attempt{ID: "work-attempt", RunID: run.ID, StepID: step.ID, PlanRevision: 1, WorkspaceID: r.WorkspaceID, Generation: 1, Status: domain.AttemptExited, Role: "worker", Purpose: "work", TokenHash: "fixture-token", TokenRevoked: true, InputRef: manifest.ID, CleanupComplete: true, OutputRef: manifest.ID, TranscriptRef: manifest.ID}
				if err := tx.InsertAttempt(ctx, attempt); err != nil {
					return err
				}
				if err := tx.WriteAttempt(ctx, attempt, domain.AttemptExited); err != nil {
					return err
				}
				if err := tx.PutCandidate(ctx, domain.Candidate{StepID: step.ID, AttemptID: attempt.ID, PlanRevision: 1, Generation: 1, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: tip}}, Manifest: manifest, Report: manifest}); err != nil {
					return err
				}
				eid := domain.EffectID("post_run_finalize:" + string(run.ID))
				if err := tx.InsertEffect(ctx, domain.Effect{ID: eid, RunID: run.ID, Kind: "post_run_finalize", Key: string(eid), State: "pending", Payload: "{}"}); err != nil {
					return err
				}
				return tx.InsertFinalization(ctx, domain.Finalization{RunID: run.ID, EffectID: eid, PolicyVersion: "local-v1", Status: "pending", Manifest: manifest})
			})
			if err != nil {
				t.Fatal(err)
			}
			archive, err := preservation.Open(t.TempDir(), git, provider, evidence)
			if err != nil {
				t.Fatal(err)
			}
			defer archive.Close()
			preserver := &failingPreserver{ResultPreserver: archive, fail: true}
			store := &lostRemovalStore{StateStore: state}
			svc := kernel.New(store, kernel.WithCheckpoints(provider), kernel.WithEvidence(evidence), kernel.WithClock(func() time.Time { return now }))
			finalizer := kernel.NewFinalizationDriver(svc, nil, kernel.WithResultPreservation(preserver, provider))
			final, err := finalizer.Advance(ctx, r.OwnerRunID)
			if outcome == domain.RunFailed {
				if err != nil || final.Status != "complete" || preserver.calls != 0 {
					t.Fatal(final, err)
				}
				if _, err := os.Lstat(r.Worktree.Path); !os.IsNotExist(err) {
					t.Fatal("failed workspace retained", err)
				}
				return
			}
			if outcome == domain.RunCancelled {
				if err != nil || final.Status != "blocked" || preserver.calls != 0 {
					t.Fatalf("cancelled result auto-disposed: %+v %v", final, err)
				}
				if _, err := provider.Inspect(ctx, r); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.RetryFinalization(ctx, r.OwnerRunID, "owner", domain.CleanupRetryCommand{CommandID: "retry-cancelled", ExpectedFinalizationVersion: final.Version, Reason: "retry cannot authorize result disposal"}); !errors.Is(err, domain.ErrConflict) {
					t.Fatal("cancelled result disposal authorized", err)
				}
				return
			}
			if err == nil {
				t.Fatal("preservation error hidden")
			}
			if _, err := provider.Inspect(ctx, r); err != nil {
				t.Fatal("preservation failure deleted source", err)
			}
			preserver.fail = false
			now = now.Add(2 * time.Second)
			if _, err := finalizer.Advance(ctx, r.OwnerRunID); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.Inspect(ctx, r); err != nil {
				t.Fatal("preservation alone deleted source", err)
			}
			store.fail = true
			if _, err := finalizer.Advance(ctx, r.OwnerRunID); err == nil {
				t.Fatal("lost deletion write ignored")
			}
			store.fail = false
			finalizer = kernel.NewFinalizationDriver(svc, nil, kernel.WithResultPreservation(preserver, provider))
			if err := finalizer.Recover(ctx, r.OwnerRunID); err != nil {
				t.Fatal(err)
			}
			final, err = finalizer.Advance(ctx, r.OwnerRunID)
			if err != nil || final.Status != "blocked" || !strings.Contains(final.Blocker, "awaiting_integration") {
				t.Fatalf("unmerged result falsely finalized: %+v %v", final, err)
			}
			if _, err := svc.RetryFinalization(ctx, r.OwnerRunID, "owner", domain.CleanupRetryCommand{CommandID: "retry-unmerged", ExpectedFinalizationVersion: final.Version, Reason: "retry cannot authorize integration"}); !errors.Is(err, domain.ErrConflict) {
				t.Fatal("retry bypassed integration", err)
			}
			w, err := state.ReadWorkspace(ctx, r.WorkspaceID)
			if err != nil || w.Lifecycle != "removed" {
				t.Fatalf("workspace not retired: %+v %v", w, err)
			}
			current, err := state.ReadResource(ctx, r.ID)
			if err != nil || current.State != "retiring" {
				t.Fatalf("branch omitted from inventory: %+v %v", current, err)
			}
			if err := provider.ObserveRemoved(ctx, current, tip); err != nil {
				t.Fatal(err)
			}
			if actual, err := git.ResolveCommit(ctx, repo, r.Worktree.Branch); err != nil || actual != tip {
				t.Fatalf("unmerged branch lost: %s %v", actual, err)
			}
			if err := evidence.Verify(ctx, preserver.result.Bundle); err != nil {
				t.Fatal(err)
			}
			if _, err := finalizer.Advance(ctx, r.OwnerRunID); err != nil {
				t.Fatal(err)
			}
			if preserver.calls != 2 {
				t.Fatal("repeated successful preservation")
			}
			now = now.Add(6 * time.Minute)
			final, err = finalizer.Advance(ctx, r.OwnerRunID)
			if err != nil || !strings.Contains(final.Blocker, "awaiting_integration") {
				t.Fatalf("completed cleanup deadline hid integration wait: %+v %v", final, err)
			}
			// This fixture starts at the trusted terminal/integration ledger.
			// The HTTP scenario independently exercises the real approval path.
			if scenario.remote {
				seedRemoteIntegrationForCleanup(t, state, current, now)
			} else {
				seedLocalIntegrationForCleanup(t, state, current, now)
			}
			branches := &countingBranchRemover{BranchRemover: provider}
			finalizer = kernel.NewFinalizationDriver(svc, nil, kernel.WithResultPreservation(preserver, provider), kernel.WithBranchRemoval(branches))
			store.failBranch = true
			if _, err := finalizer.Advance(ctx, r.OwnerRunID); err == nil {
				t.Fatal("branch removal commit loss hidden")
			}
			if absent, err := git.RefAbsent(ctx, repo, r.Worktree.Branch); err != nil || !absent {
				t.Fatal("branch was not removed", absent, err)
			}
			store.failBranch = false
			if err := finalizer.Recover(ctx, r.OwnerRunID); err != nil {
				t.Fatal(err)
			}
			final, err = finalizer.Advance(ctx, r.OwnerRunID)
			if err != nil || final.Status != "complete" || branches.calls != 1 || branches.observations != 1 || preserver.calls != 2 {
				t.Fatal("branch cleanup recovery repeated work", final, err, branches, preserver.calls)
			}
			current, err = state.ReadResource(ctx, r.ID)
			if err != nil || current.State != "removed" {
				t.Fatal("branch tombstone missing", current, err)
			}
		})
	}
}

type countingBranchRemover struct {
	ports.BranchRemover
	calls, observations int
}

func (b *countingBranchRemover) RemoveBranch(ctx context.Context, key string, r domain.BranchRemoval) error {
	b.calls++
	return b.BranchRemover.RemoveBranch(ctx, key, r)
}
func (b *countingBranchRemover) ObserveBranchRemoved(ctx context.Context, key string, r domain.BranchRemoval) error {
	b.observations++
	return b.BranchRemover.ObserveBranchRemoved(ctx, key, r)
}
func seedLocalIntegrationForCleanup(t *testing.T, state *sqlite.Store, r domain.Resource, now time.Time) {
	t.Helper()
	ctx := context.Background()
	err := state.Transact(ctx, func(tx ports.StateTx) error {
		project, err := tx.ReadProject(ctx, "p")
		if err != nil {
			return err
		}
		candidate, err := tx.ReadCandidate(ctx, "work")
		if err != nil {
			return err
		}
		key := "local_integrate:" + string(r.OwnerRunID)
		proof := domain.LocalIntegration{EffectID: domain.EffectID(key), RunID: r.OwnerRunID, Actor: "owner", PolicyVersion: "local-ff-v1", Project: project, PlanRevision: 1, Candidate: candidate, BatchID: "accepted", ContractHash: "approved", Status: "succeeded", ResultingOID: r.Worktree.BaseOID, ObservedOID: r.Worktree.BaseOID, ObservedAt: now.UnixMilli(), Command: domain.LocalIntegrationCommand{CommandID: "approved-local", ExpectedRunVersion: 1, StableRef: project.StableRef, ExpectedStableOID: r.Worktree.BaseOID, CandidateOID: r.Worktree.BaseOID, Reason: "trusted integration fixture"}}
		raw, err := domain.EncodeStrict(proof)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: proof.EffectID, RunID: r.OwnerRunID, Kind: "local_integrate", Key: key, State: "succeeded", Payload: string(raw)}); err != nil {
			return err
		}
		f, err := tx.ReadFinalization(ctx, r.OwnerRunID)
		if err != nil {
			return err
		}
		parent, err := tx.ReadEffect(ctx, f.EffectID)
		if err != nil {
			return err
		}
		parent.ManagementDeadline = now.Add(5 * time.Minute).UnixMilli()
		if err := tx.WriteManagedEffect(ctx, parent, "executing"); err != nil {
			return err
		}
		f.Status = "running"
		return tx.CASFinalization(ctx, f, f.Version)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// This test starts from a trusted confirmation ledger; integration tests create
// that ledger through PR/commit/evidence observation. Here real OS resources must
// retire even though no local integrate_local action was performed.
func seedRemoteIntegrationForCleanup(t *testing.T, state *sqlite.Store, r domain.Resource, now time.Time) {
	t.Helper()
	ctx := t.Context()
	err := state.Transact(ctx, func(tx ports.StateTx) error {
		project, err := tx.ReadProject(ctx, "p")
		if err != nil {
			return err
		}
		candidate, err := tx.ReadCandidate(ctx, "work")
		if err != nil {
			return err
		}
		repository := domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}
		registration := domain.PRRepositoryRecord{Registration: domain.PRRepositoryRegistration{ProjectID: "p", RemoteID: "origin", Repository: repository}, Owner: "owner", Remote: domain.SyncRemote{Owner: "owner", Registration: domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://github.com/fixture/project.git", StableRef: "refs/heads/main"}}}
		link := domain.PRLink{RunID: r.OwnerRunID, Actor: "owner", Repository: registration, PRID: "91", PRNumber: 7, PlanRevision: 1, Candidate: candidate, BatchID: "accepted", ContractHash: "approved", CreatedAt: now.UnixMilli()}
		resultOID, treeOID := strings.Repeat("e", 40), strings.Repeat("d", 40)
		pr := domain.PRObservation{Repository: repository, ID: "91", Number: 7, URL: "https://github.com/fixture/project/pull/7", State: domain.PRMerged, HeadRepositoryID: "42", HeadRef: "codex/" + string(r.OwnerRunID), HeadOID: candidate.Target.Commit.OID, BaseRef: "main", BaseOID: resultOID, ResultingOID: resultOID, MergedAt: now.UnixMilli(), ObservedAt: now.UnixMilli(), ProviderVersion: "fixture", Mergeability: domain.PRMergeUnknown}
		proof := domain.RemoteMergeObservation{Version: "remote-tree-v1", RunID: r.OwnerRunID, Actor: "owner", Project: project, Link: link, Before: pr, After: &pr, Commit: &domain.RemoteCommitObservation{Repository: repository, OID: resultOID, TreeOID: treeOID, Parents: []string{r.Worktree.BaseOID}, ObservedAt: now.UnixMilli(), ProviderVersion: "fixture"}, Integration: &domain.CandidateIntegrationObservation{ProjectID: "p", RepoID: "r", HeadOID: candidate.Target.Commit.OID, BaseOID: r.Worktree.BaseOID, TargetOID: candidate.Target.Commit.OID, TreeOID: treeOID, Relation: "head_contains_base", ObservedAt: now.UnixMilli()}, ObservedAt: now.UnixMilli()}
		if !proof.Confirmed() {
			t.Fatal("invalid trusted confirmation fixture", proof)
		}
		raw, err := domain.EncodeStrict(proof)
		if err != nil {
			return err
		}
		key := "remote_merge_confirmed:" + string(r.OwnerRunID)
		if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID(key), RunID: r.OwnerRunID, Kind: "remote_merge_confirmed", Key: key, State: "succeeded", Payload: string(raw)}); err != nil {
			return err
		}
		f, err := tx.ReadFinalization(ctx, r.OwnerRunID)
		if err != nil {
			return err
		}
		parent, err := tx.ReadEffect(ctx, f.EffectID)
		if err != nil {
			return err
		}
		parent.ManagementDeadline = now.Add(5 * time.Minute).UnixMilli()
		if err := tx.WriteManagedEffect(ctx, parent, "executing"); err != nil {
			return err
		}
		f.Status = "running"
		return tx.CASFinalization(ctx, f, f.Version)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func commitCleanupCandidate(t *testing.T, path string) {
	t.Helper()
	runner, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	out, err := runner.Run(t.Context(), process.Spec{OperationKey: "remote-candidate", Executable: "/usr/bin/git", Args: []string{"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "candidate absent from local stable"}, CWD: path, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
	if err != nil || !out.ExitKnown || out.ExitCode != 0 {
		t.Fatal(out, err)
	}
}

func TestPauseCheckpointPublicationAndRecovery(t *testing.T) {
	provider, git, repo := fixture(t)
	ctx := t.Context()
	r := resource(t, provider, git, repo, "checkpoint-run")
	if _, err := provider.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "present"
	if err := os.WriteFile(filepath.Join(r.Worktree.Path, "source.txt"), []byte("paused"), 0600); err != nil {
		t.Fatal(err)
	}
	evidence, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer evidence.Close()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	bare := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("/usr/bin/git", "init", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	err = state.Transact(ctx, func(tx ports.StateTx) error {
		project := domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: r.Worktree.RepoPath, CommonDir: r.Worktree.CommonDir, StableRef: "refs/heads/main", WorkspaceRoot: filepath.Dir(filepath.Dir(r.Worktree.Path))}
		if err := tx.InsertProject(ctx, project); err != nil {
			return err
		}
		run := domain.Run{ID: r.OwnerRunID, Status: domain.RunActive, Version: 1, PlanRevision: 1, Request: domain.IntakeRequest{Routing: &domain.RoutingRequest{Assessment: domain.TaskAssessment{Paths: []string{"source.txt"}}}, Actor: "owner", Source: "cli", ExternalKey: "terminal", ProjectID: "p", RepoID: "r", Text: "fixture", Goal: domain.GoalValidated}}
		if err := tx.InsertRun(ctx, run); err != nil {
			return err
		}
		if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: run.ID, Revision: 1, Plan: domain.Plan{Workflow: "quick-code"}}); err != nil {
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

		return tx.InsertSyncRemote(ctx, domain.SyncRemote{Owner: "owner", PolicyVersion: "sync-v1", CreatedAt: 1, Registration: domain.SyncRemoteRegistration{ID: "backup", ProjectID: "p", Endpoint: bare, StableRef: "refs/heads/main"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(state, kernel.WithEvidence(evidence), kernel.WithCheckpoints(provider))
	id := r.OwnerRunID
	if _, err := svc.ControlCheckpoint(ctx, id, "other", "cancel_discard", 1, nil); err == nil {
		t.Fatal("foreign discard")
	}
	if _, err := svc.ControlCheckpoint(ctx, id, "owner", "pause", 1, nil); err != nil {
		t.Fatal("pause", err)
	}
	if _, err := svc.ControlCheckpoint(ctx, id, "owner", "cancel_discard", 1, nil); err == nil {
		t.Fatal("stale override")
	}
	run, err := svc.FinishRun(ctx, id)
	if err != nil {
		t.Fatal("finish", err)
	}
	driver := kernel.NewFinalizationDriver(svc, nil)
	final, err := driver.Advance(ctx, id)
	if err != nil || final.Status != "complete" {
		t.Fatal("cleanup", final, err)
	}
	got, err := svc.ControlCheckpoint(ctx, id, "owner", "checkpoint", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	cp := got.(domain.Checkpoint)
	if cp.OID == "" || cp.Intent != "pause" || cp.Bytes == 0 {
		t.Fatal(cp)
	}
	cmd := domain.SyncCommand{CommandID: "approval", ExpectedRunVersion: run.Version, RemoteID: "backup", CandidateOID: cp.OID, Reason: "private fixture"}
	for range 2 {
		if _, err := svc.ControlCheckpoint(ctx, id, "owner", "publish_checkpoint", run.Version, &cmd); err != nil {
			t.Fatal("publish", err)
		}
	}
	if err := os.Rename(bare, bare+".offline"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ControlCheckpoint(ctx, id, "owner", "publish_checkpoint", run.Version, &cmd); err == nil {
		t.Fatal("unobserved remote")
	}
	if err := os.Rename(bare+".offline", bare); err != nil {
		t.Fatal(err)
	}
	if absent, err := git.RefAbsent(ctx, repo, cp.Ref); err != nil || !absent {
		t.Fatal("verified publication retained local checkpoint", err)
	}
	if _, err := svc.ControlCheckpoint(ctx, id, "owner", "resume_checkpoint", run.Version, nil); err == nil {
		t.Fatal("implicit remote read")
	}
	publish := cmd
	cmd.CommandID = "owner-restore"
	path, err := svc.ControlCheckpoint(ctx, id, "owner", "resume_checkpoint", run.Version, &cmd)
	if err != nil {
		t.Fatal("resume", err)
	}
	data, err := os.ReadFile(filepath.Join(path.(string), "source.txt"))
	if err != nil || string(data) != "paused" {
		t.Fatal(err)
	}
	if _, err := svc.ControlCheckpoint(ctx, id, "owner", "publish_checkpoint", run.Version, &publish); err != nil {
		t.Fatal(err)
	}
	if oid, err := git.ResolveReference(ctx, repo, cp.Ref); err != nil || oid != cp.OID {
		t.Fatal("replay pruned restored ref", err)
	}
}

func TestCancelWithoutPaths(t *testing.T) {
	for _, started := range []bool{false, true} {
		provider, git, repo := fixture(t)
		ctx := t.Context()
		r := resource(t, provider, git, repo, "cancel-run")
		state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		defer state.Close()
		evidence, err := evidencefs.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer evidence.Close()
		id := r.OwnerRunID
		err = state.Transact(ctx, func(tx ports.StateTx) error {
			project := domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: r.Worktree.RepoPath, CommonDir: r.Worktree.CommonDir, StableRef: "refs/heads/main", WorkspaceRoot: filepath.Dir(filepath.Dir(r.Worktree.Path))}
			if err := tx.InsertProject(ctx, project); err != nil {
				return err
			}
			return tx.InsertRun(ctx, domain.Run{ID: id, Status: domain.RunPlanning, Version: 1, PlanRevision: 1, Request: domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "cancel", ProjectID: "p", RepoID: "r", Text: "fixture", Goal: domain.GoalValidated}})
		})
		if err != nil {
			t.Fatal(err)
		}
		svc := kernel.New(state, kernel.WithEvidence(evidence), kernel.WithCheckpoints(provider))
		if _, err := svc.PrepareWorktree(ctx, id, "owner", r.Worktree); err != nil {
			t.Fatal(err)
		}
		if started {
			if err := kernel.NewWorkspaceDriver(svc, provider).PrepareEffect(ctx, r.EffectID); err != nil {
				t.Fatal(err)
			}
		}
		if err := svc.Cancel(ctx, id, "owner"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.FinishRun(ctx, id); err != nil {
			t.Fatal(err)
		}
		final, err := kernel.NewFinalizationDriver(svc, nil).Advance(ctx, id)
		if err != nil || final.Status != "complete" {
			t.Fatal(started, final, err)
		}
		if _, err := os.Lstat(r.Worktree.Path); !os.IsNotExist(err) {
			t.Fatal("tree remains")
		}
		if absent, err := git.RefAbsent(ctx, repo, r.Worktree.Branch); err != nil || !absent {
			t.Fatal("branch remains", err)
		}
	}
}
