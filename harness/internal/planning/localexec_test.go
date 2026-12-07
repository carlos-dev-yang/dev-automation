//go:build darwin

package planning_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/localexec"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

// The helper consumes the actual provider argv/stdin/environment through an OS
// process. It never calls a paid model and never changes production dispatch.
func TestHarnessCLIProcess(t *testing.T) {
	scenario := os.Getenv("HARNESS_CLI_FIXTURE")
	if scenario == "" {
		return
	}
	args := os.Args
	value := func(key string) string {
		i := slices.Index(args, key)
		if i < 0 || i+1 >= len(args) {
			return ""
		}
		return args[i+1]
	}
	prompt, err := io.ReadAll(io.LimitReader(os.Stdin, 4<<20))
	if err != nil || !bytes.Contains(prompt, []byte("원문 payload")) || value("-m") != "small" || value("-s") != "read-only" || !slices.Contains(args, "--ephemeral") || !slices.Contains(args, "model_reasoning_effort=\"low\"") || os.Getenv("RD_ATTEMPT_TOKEN") == "" {
		os.Exit(21)
	}
	if _, err := os.Stat(value("--output-schema")); err != nil {
		os.Exit(22)
	}
	if scenario == "source_answer" || scenario == "source_dirty" {
		data, err := os.ReadFile(filepath.Join(value("-C"), "source.txt"))
		if err != nil || string(data) != "pinned first revision" {
			os.Exit(25)
		}
	}
	if scenario == "source_dirty" {
		if err := os.WriteFile(filepath.Join(value("-C"), "unexpected.txt"), []byte("keep this progress"), 0600); err != nil {
			os.Exit(26)
		}
	}
	if scenario == "wait" {
		time.Sleep(time.Minute)
		os.Exit(23)
	}
	fmt.Println(`{"type":"thread.started","thread_id":"fixture-session"}`)
	fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":8}}`)
	if scenario == "truncated" {
		fmt.Print(strings.Repeat("x", 2<<20))
	}
	if scenario != "missing_report" {
		raw, _ := json.Marshal(domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "Answer ready", ProgressRef: "answer", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "markdown", Content: "실제 프로세스가 반환한 답변"}})
		if err := os.WriteFile(value("-o"), raw, 0600); err != nil {
			os.Exit(24)
		}
	}
	if scenario == "nonzero" {
		os.Exit(7)
	}
	os.Exit(0)
}

type cliFixtureProcess struct {
	*process.Manager
	scenario string
}

type localSource struct{ calls int }

func (s *localSource) Inspect(_ context.Context, r domain.Resource) (gitadapter.Snapshot, error) {
	s.calls++
	return gitadapter.Snapshot{Path: r.Worktree.Path, CommonDir: r.Worktree.CommonDir, Branch: r.Worktree.Branch, OID: r.Worktree.BaseOID, Dirty: s.calls > 1}, nil
}

func (p cliFixtureProcess) Start(ctx context.Context, spec process.Spec) (process.StartResult, error) {
	executable, err := os.Executable()
	if err != nil {
		return process.StartResult{Outcome: "not_started"}, err
	}
	spec.Executable = executable
	spec.Args = append([]string{"-test.run=^TestHarnessCLIProcess$", "--"}, spec.Args...)
	spec.Env = append(spec.Env, "HARNESS_CLI_FIXTURE="+p.scenario, "GORACE=atexit_sleep_ms=0")
	return p.Manager.Start(ctx, spec)
}

func TestLocalExecutorConsumesApprovedInputAndCollectsBoundedProcessEvidence(t *testing.T) {
	for _, scenario := range []string{"answer", "missing_report", "nonzero", "truncated", "wait", "source_changed"} {
		t.Run(scenario, func(t *testing.T) {
			compiler, evidence, run, cap, evidenceRoot := fixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			var workspace domain.WorkspaceID
			var generation int64
			if scenario == "source_changed" {
				workspace = "run:run"
				generation = 1
			}
			plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", workspace)
			if err != nil {
				t.Fatal(err)
			}
			run.Status = domain.RunActive
			step := domain.Step{ID: "answer", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}
			ready, err := compiler.Prepare(ctx, domain.InputScope{Run: run, Plan: plan, Step: step, Role: "reader", Purpose: "work", Generation: generation})
			if err != nil {
				t.Fatal(err)
			}
			manager, err := process.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer manager.Close()
			executor, err := localexec.Open(t.TempDir(), cliFixtureProcess{manager, scenario}, &localSource{}, evidence, localexec.Config{Executable: "/registered/codex", Version: cap.Version, Models: cap.Models, Efforts: cap.Efforts})
			if err != nil {
				t.Fatal(err)
			}
			defer executor.Close()
			request := domain.StartRequest{OperationKey: "attempt:local", AttemptID: "local", RunID: run.ID, Role: "reader", Purpose: "work", Token: "ephemeral-token", InputRef: ready.Manifest.ID, Input: ready.Manifest, SessionPolicy: "fresh", Deadline: time.Now().Add(5 * time.Second).UnixMilli(), Binding: domain.ExecutionBinding{RunID: run.ID, StepID: step.ID, PlanRevision: 1, PlanHash: plan.ContractHash, Role: "reader", Purpose: "work"}}
			runtime, err := executor.DescribeRuntime(request)
			if err != nil {
				t.Fatal(err)
			}
			runtime.OwnerToken = "fixture-runtime-owner"
			request.Runtime = &domain.Resource{ID: "execution:local", OwnerRunID: run.ID, Kind: "local_execution", Ownership: "exclusive", CleanupPhase: "post_run", State: "creating", Version: 1, Runtime: &runtime}
			if scenario == "source_changed" {
				request.Binding.WorkspaceID, request.Binding.Generation = workspace, generation
				request.CWD = t.TempDir()
				request.Resource = &domain.Resource{ID: "workspace:run", OwnerRunID: run.ID, WorkspaceID: workspace, Kind: "worktree", Ownership: "exclusive", State: "present", Worktree: domain.WorktreeSpec{Path: request.CWD, RepoPath: "/registered/repo", CommonDir: "/registered/repo/.git", Branch: "refs/heads/codex/run", BaseOID: strings.Repeat("a", 40), OwnerToken: "owned"}}
			}
			wrong := request
			wrong.Binding.StepID = "foreign"
			if started, err := executor.Start(ctx, wrong); err == nil || started.Outcome != "not_started" {
				t.Fatal("foreign input execution authorized")
			}
			started, err := executor.Start(ctx, request)
			if err != nil || started.Outcome != "started" {
				t.Fatalf("start: %+v %v", started, err)
			}
			id := domain.ExecutionIdentity{AttemptID: request.AttemptID, OperationKey: request.OperationKey, Handle: started.Handle}
			defer func() {
				executor.Stop(context.Background(), id, "test_cleanup")
				executor.Collect(context.Background(), id)
			}()
			if repeated, err := executor.Start(ctx, request); err == nil || (repeated.Outcome != "unknown" && scenario != "source_changed") {
				t.Fatal("same operation respawned")
			}
			if scenario == "wait" {
				observed, err := executor.Stop(ctx, id, "cancelled")
				if err != nil || observed.State != "exited" {
					t.Fatalf("cancel: %+v %v", observed, err)
				}
			} else {
				for {
					observed, err := executor.Observe(ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					if observed.State == "exited" {
						break
					}
					select {
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			collected, err := executor.Collect(ctx, id)
			if err != nil || !collected.CleanupComplete || !collected.Output.Valid() || !collected.Transcript.Valid() {
				t.Fatalf("collection: %+v %v", collected, err)
			}
			raw, err := evidence.Read(ctx, collected.Output)
			if err != nil {
				t.Fatal(err)
			}
			report, parseErr := domain.ParseWorkerReport(raw)
			if scenario == "answer" || scenario == "source_changed" {
				if parseErr != nil || report.Artifact == nil || report.Artifact.Content != "실제 프로세스가 반환한 답변" {
					t.Fatalf("lost output: %s %v", raw, parseErr)
				}
			} else if parseErr == nil {
				t.Fatal("incomplete/failed execution produced accepted report")
			}
			if scenario == "source_changed" && !collected.Dirty {
				t.Fatal("read-only source modification omitted")
			}
			transcript, err := evidence.Read(ctx, collected.Transcript)
			if err != nil || strings.Contains(string(transcript), "ephemeral-token") {
				t.Fatal("transcript missing or token persisted")
			}
			if scenario == "answer" {
				resource := *request.Runtime
				resource.State = "retiring"
				cleanup := domain.RuntimeCleanup{Resource: resource, Attempt: domain.Attempt{ID: id.AttemptID, RunID: run.ID, Status: domain.AttemptExited, CleanupComplete: true, StartOutcome: "started", Handle: id.Handle, InputRef: ready.Manifest.ID, OutputRef: collected.Output.ID, TranscriptRef: collected.Transcript.ID}, Input: ready.Manifest, Output: collected.Output, Transcript: collected.Transcript}
				legacy := cleanup
				legacy.Attempt.StartOutcome = "unknown"
				if err := executor.RemoveRuntime(ctx, legacy); err == nil {
					t.Fatal("unknown legacy spawn waived raw evidence")
				}
				// A receipt report can replace the candidate input, but the original
				// collection evidence must still exist before deleting captures.
				original, err := evidence.Read(ctx, collected.Output)
				if err != nil {
					t.Fatal(err)
				}
				submitted := save(t, evidence, map[string]string{"report": "submitted separately"})
				cleanup.RawOutput = collected.Output
				cleanup.Attempt.RawOutputRef = collected.Output.ID
				cleanup.Output = submitted
				cleanup.Attempt.OutputRef = submitted.ID
				object := filepath.Join(evidenceRoot, "objects", collected.Output.Hash)
				if err := os.WriteFile(object, []byte("corrupt raw output"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := executor.RemoveRuntime(ctx, cleanup); err == nil {
					t.Fatal("raw evidence loss permitted runtime deletion")
				}
				if _, err := os.Stat(resource.Runtime.Path); err != nil {
					t.Fatal("runtime lost", err)
				}
				if err := os.WriteFile(object, original, 0600); err != nil {
					t.Fatal(err)
				}
				userFile := filepath.Join(resource.Runtime.Path, "user-data")
				if err := os.WriteFile(userFile, []byte("unregistered"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := executor.RemoveRuntime(ctx, cleanup); err == nil {
					t.Fatal("unregistered runtime file discarded")
				}
				if _, err := os.Stat(userFile); err != nil {
					t.Fatal("user data lost")
				}
				if err := os.Remove(userFile); err != nil {
					t.Fatal(err)
				}
				if err := executor.RemoveRuntime(ctx, cleanup); err != nil {
					t.Fatal(err)
				}
				if replay, err := executor.Start(ctx, request); err == nil || replay.Outcome != "unknown" {
					t.Fatal("retired operation respawned")
				}
				if _, err := os.Lstat(resource.Runtime.Path); !os.IsNotExist(err) {
					t.Fatal("execution directory retained")
				}
				if _, err := manager.Lookup(ctx, id.OperationKey); !os.IsNotExist(err) {
					t.Fatal("duplicate process output retained")
				}
				if err := executor.RemoveRuntime(ctx, cleanup); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(resource.Runtime.Path, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(userFile, []byte("new occupant"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := executor.RemoveRuntime(ctx, cleanup); err == nil {
					t.Fatal("recreated path removed")
				}
				if _, err := os.Stat(userFile); err != nil {
					t.Fatal("replacement occupant lost")
				}
			}
		})
	}
}

func TestLocalExecutorRequiresPositiveNonExecutionProof(t *testing.T) {
	compiler, evidence, run, cap, _ := fixture(t)
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	executor, err := localexec.Open(t.TempDir(), manager, nil, evidence, localexec.Config{Executable: "/registered/codex", Version: cap.Version, Models: cap.Models, Efforts: cap.Efforts})
	if err != nil {
		t.Fatal(err)
	}
	defer executor.Close()
	id := domain.ExecutionIdentity{AttemptID: "unstarted", OperationKey: "attempt:unstarted"}
	if _, err := executor.Collect(context.Background(), id); err == nil {
		t.Fatal("missing marker treated as not started")
	}
	id.NotStartedConfirmed = true
	result, err := executor.Collect(context.Background(), id)
	if err != nil || !result.CleanupComplete || !result.Output.Valid() {
		t.Fatalf("proven unstarted cancellation stuck: %+v %v", result, err)
	}
	ctx := context.Background()
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	input, err := compiler.Prepare(ctx, domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "step", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}, Role: "reader", Purpose: "work"})
	if err != nil {
		t.Fatal(err)
	}
	spec, err := executor.DescribeRuntime(domain.StartRequest{AttemptID: id.AttemptID, OperationKey: id.OperationKey})
	if err != nil {
		t.Fatal(err)
	}
	spec.OwnerToken = "never-spawned-owner"
	resource := domain.Resource{ID: "execution:" + string(id.AttemptID), OwnerRunID: run.ID, Kind: "local_execution", Ownership: "exclusive", CleanupPhase: "post_run", State: "retiring", Runtime: &spec}
	cleanup := domain.RuntimeCleanup{Resource: resource, Attempt: domain.Attempt{ID: id.AttemptID, RunID: run.ID, Status: domain.AttemptExited, StartOutcome: "not_started", CleanupComplete: true, InputRef: input.Manifest.ID, OutputRef: result.Output.ID, TranscriptRef: result.Transcript.ID}, Input: input.Manifest, Output: result.Output, Transcript: result.Transcript}
	if err := executor.RemoveRuntime(ctx, cleanup); err != nil {
		t.Fatalf("unstarted runtime cleanup blocked: %v", err)
	}
}
