package planning_test

import (
	"context"
	"errors"
	"testing"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/localexec"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type fixedRecoverySource struct{ snapshot gitadapter.Snapshot }

func (s fixedRecoverySource) Inspect(context.Context, domain.Resource) (gitadapter.Snapshot, error) {
	return s.snapshot, nil
}

type countedRecoveryProcess struct {
	cliFixtureProcess
	starts int
}

func (p *countedRecoveryProcess) Start(ctx context.Context, spec process.Spec) (process.StartResult, error) {
	p.starts++
	return p.cliFixtureProcess.Start(ctx, spec)
}

// Called after the real recovery compiler assembled its immutable input. The
// source observation is a port fixture; permitted work runs a real OS helper.
func checkRecoveryStart(t *testing.T, store ports.EvidenceStore, scope domain.InputScope, ready domain.ReadyInput, loaded contextassembly.PreparedInput) {
	t.Helper()
	ctx := context.Background()
	for _, scenario := range []string{"clean", "dirty", "head_changed"} {
		t.Run("recovery_start_"+scenario, func(t *testing.T) {
			manager, err := process.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer manager.Close()
			processPort := &countedRecoveryProcess{cliFixtureProcess: cliFixtureProcess{manager, "answer"}}
			oid := scope.Plan.Recovery.Failure.Candidate.Target.Commit.OID
			if scenario == "head_changed" {
				oid = "external-commit"
			}
			source := fixedRecoverySource{gitadapter.Snapshot{OID: oid, Dirty: scenario == "dirty"}}
			policy := loaded.Manifest.Requested
			executor, err := localexec.Open(t.TempDir(), processPort, source, store, localexec.Config{Executable: "/registered/codex", Version: loaded.Manifest.AdapterVersion, Models: []string{policy.Model}, Efforts: []string{policy.Effort}})
			if err != nil {
				t.Fatal(err)
			}
			defer executor.Close()
			binding := *loaded.Manifest.Binding
			request := domain.StartRequest{OperationKey: "attempt:repair", AttemptID: "repair", RunID: scope.Run.ID, Role: policy.Role, Purpose: "work", Token: "ephemeral", InputRef: ready.Manifest.ID, Input: ready.Manifest, SessionPolicy: "fresh", Deadline: time.Now().Add(5000 * time.Millisecond).UnixMilli(), Binding: binding, Mutable: true, CWD: t.TempDir()}
			request.Resource = &domain.Resource{ID: "workspace:" + string(scope.Run.ID), OwnerRunID: scope.Run.ID, WorkspaceID: binding.WorkspaceID, Kind: "worktree", Ownership: "exclusive", State: "present", Worktree: domain.WorktreeSpec{Path: request.CWD, RepoPath: "/registered/repo", CommonDir: "/registered/repo/.git", Branch: "refs/heads/codex/" + string(scope.Run.ID), BaseOID: "base", OwnerToken: "owned"}}
			runtime, err := executor.DescribeRuntime(request)
			if err != nil {
				t.Fatal(err)
			}
			runtime.OwnerToken = "runtime-owner"
			request.Runtime = &domain.Resource{ID: "execution:repair", OwnerRunID: scope.Run.ID, Kind: "local_execution", Ownership: "exclusive", CleanupPhase: "post_run", State: "creating", Runtime: &runtime}
			started, err := executor.Start(ctx, request)
			if started.Handle.StartIdentity != "" {
				identity := domain.ExecutionIdentity{AttemptID: request.AttemptID, OperationKey: request.OperationKey, Handle: started.Handle}
				defer func() { executor.Stop(ctx, identity, "test_cleanup"); executor.Collect(ctx, identity) }()
			}
			if scenario == "clean" {
				if err != nil || started.Outcome != "started" || processPort.starts != 1 {
					t.Fatal("valid recovery did not start", started, err, processPort.starts)
				}
			} else {
				if !errors.Is(err, domain.ErrConflict) || started.Outcome != "not_started" || processPort.starts != 0 {
					t.Fatal("changed recovery source reached process", scenario, started, err, processPort.starts)
				}
			}
		})
	}
}
