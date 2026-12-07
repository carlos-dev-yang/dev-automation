package planning_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/localexec"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/workspace"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func save(t *testing.T, store *evidencefs.Store, value any) domain.ArtifactRef {
	t.Helper()
	raw, err := domain.EncodeStrict(value)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := store.Stage(context.Background(), bytes.NewReader(raw), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := store.Finalize(context.Background(), stage)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}
func fixture(t *testing.T) (*planning.Compiler, *evidencefs.Store, domain.Run, domain.ExecutorCapability, string) {
	t.Helper()
	return fixtureWithTimeout(t, 1000)
}
func fixtureWithTimeout(t *testing.T, timeoutMillis int64) (*planning.Compiler, *evidencefs.Store, domain.Run, domain.ExecutorCapability, string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	store, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"core/SKILL.md": {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nPreserve sources.\n")}}))
	if err != nil {
		t.Fatal(err)
	}
	skills, err := catalog.SaveSnapshot(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2,
		Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"core"}, ContextBudgetBytes: 16384, TimeoutMillis: timeoutMillis}},
		Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", Requirements: []string{"cite-sources"}, RequiredRoles: []string{}, Checks: []domain.CheckSpec{}}}}}}
	request := domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "chat", ExternalKey: "message-1", Text: "설명해줘", Payload: `{"details":"원문 payload"}`, Attachments: []domain.Attachment{{Ref: "attachment-1", Hash: "known-hash"}}, Goal: domain.GoalAnswer}
	run := domain.Run{ID: "run", PlanRevision: 1, Status: domain.RunPlanning, Version: 1, Request: request, InputHash: request.Hash(), TrustSources: []domain.TrustSourceRef{{Kind: "settings", Scope: "global", Generation: 1, Snapshot: save(t, store, settings)}, {Kind: "skills", Scope: "global", Generation: 1, Snapshot: skills}}}
	cap := domain.ExecutorCapability{Adapter: "local", Version: "1", Models: []string{"small"}, Efforts: []string{"low"}, ReportSchemas: []string{"worker-v2"}, FreshSession: true}
	return planning.New(store, []domain.ExecutorCapability{cap}), store, run, cap, root
}
func TestCompiledPlanRestoresOriginalRequestAndRefusesPolicyOrSourceSubstitution(t *testing.T) {
	compiler, store, run, cap, _ := fixture(t)
	ctx := context.Background()
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || len(plan.Steps[0].RequiredRoles) != 0 || plan.Steps[0].Mutable {
		t.Fatal("simple inquiry became heavyweight")
	}
	run.Status = domain.RunActive
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "step", RunID: run.ID, PlanRevision: 1, Ordinal: 0, Spec: plan.Steps[0]}, Role: "reader", Purpose: "work"}
	input, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, store, input.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"원문 payload", "attachment-1", "message-1", "Preserve sources."} {
		if !strings.Contains(string(loaded.Prompt), part) {
			t.Fatalf("request or skill lost: %s", part)
		}
	}
	if err := compiler.Verify(ctx, input.Manifest); err != nil {
		t.Fatal(err)
	}
	scope.Plan.Steps = append([]domain.StepSpec(nil), plan.Steps...)
	scope.Plan.Steps[0].Requirements = []string{"weakened"}
	scope.Step.Spec = scope.Plan.Steps[0]
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("changed plan reused approved input")
	}
	scope.Plan = plan
	scope.Step.Spec = plan.Steps[0]
	scope.Run.TrustSources = append([]domain.TrustSourceRef(nil), run.TrustSources...)
	scope.Run.TrustSources[0].Generation++
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("plan attached to different activation")
	}
}
func TestMissingSourceAndUnsupportedRoleCapabilityBlockRealInput(t *testing.T) {
	compiler, store, run, _, root := fixture(t)
	ctx := context.Background()
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "step", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}, Role: "reader", Purpose: "work"}
	if _, err := planning.New(store, nil).Prepare(ctx, scope); err == nil {
		t.Fatal("unknown adapter accepted")
	}
	if err := os.Remove(filepath.Join(root, "objects", run.TrustSources[1].Snapshot.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("missing source replaced with checkout")
	}
}

func TestKernelActivatesAndClaimsOnlyPersistedCompiledInput(t *testing.T) {
	exerciseCompiledExecution(t, "")
}
func TestKernelPinsStableSourceThroughExecutionAndAnswer(t *testing.T) {
	exerciseCompiledExecution(t, "source_answer")
}
func TestReadOnlySourceMutationPreservesViewAndRequiresDecision(t *testing.T) {
	exerciseCompiledExecution(t, "source_dirty")
}
func exerciseCompiledExecution(t *testing.T, sourceMode string) {
	withSource := sourceMode != ""
	t.Helper()
	// Source identity is the contract under test, not a one-second throughput SLA.
	// Real Git observations and the race-instrumented child share package-test load.
	timeoutMillis := int64(1000)
	if withSource {
		timeoutMillis = 10000
	}
	compiler, evidence, run, cap, _ := fixtureWithTimeout(t, timeoutMillis)
	ctx := context.Background()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	// Seed the already accepted intake boundary; this scenario exercises plan→claim.
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(state, kernel.WithExecutionInputs(compiler), kernel.WithEvidence(evidence))
	var sourceProvider *workspace.Provider
	var pinned *domain.SourceBinding
	var plan domain.Plan
	if withSource {
		sourceProvider, pinned = preparePinnedFixture(t, ctx, state, svc, run)
		plan, err = compiler.CompileFromSource(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "stable:p", *pinned)
	} else {
		plan, err = compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	if withSource {
		wrong := *pinned
		wrong.OID = strings.Repeat("f", 40)
		changedSource, err := compiler.CompileFromSource(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "stable:p", wrong)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetPlan(ctx, run.ID, "owner", run.Version, changedSource); err == nil {
			t.Fatal("foreign OID activated")
		}
	}
	changed := plan
	changed.BudgetCalls++
	if _, err := svc.SetPlan(ctx, run.ID, "owner", run.Version, changed); err == nil {
		t.Fatal("modified budget activated")
	}
	active, err := svc.SetPlan(ctx, run.ID, "owner", run.Version, plan)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := state.FindActionCandidates(ctx, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("ready: %v %v", ids, err)
	}
	claim, err := svc.Claim(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if claim.Attempt.RunID != active.ID || claim.Attempt.InputRef == plan.InputRef {
		t.Fatal("attempt lacks its prepared manifest")
	}
	var input domain.ArtifactRef
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		input, err = tx.ReadArtifact(ctx, claim.Attempt.InputRef)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, evidence, input, cap)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Manifest.Source.Equal(pinned) {
		t.Fatal("kernel lost pinned source")
	}
	if !strings.Contains(string(loaded.Prompt), "message-1") {
		t.Fatal("kernel claim lost intake body")
	}
	budget, err := state.ReadBudget(ctx, run.ID)
	if err != nil || budget.Reserved != 1 {
		t.Fatalf("claim budget: %+v %v", budget, err)
	}
	// Exercise actual immutable input → report → candidate → terminal artifacts.
	// The CLI helper is a real OS process; no paid provider is called.
	effects, err := state.PendingEffects(ctx, 10)
	if err != nil || len(effects) != 1 {
		t.Fatalf("start effect: %+v %v", effects, err)
	}
	effect := effects[0].ID
	manager, err := process.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	var source localexec.Source
	scenario := "answer"
	if withSource {
		source = sourceProvider
		scenario = sourceMode
	}
	executor, err := localexec.Open(t.TempDir(), cliFixtureProcess{manager, scenario}, source, evidence, localexec.Config{Executable: "/registered/codex", Version: cap.Version, Models: cap.Models, Efforts: cap.Efforts})
	if err != nil {
		t.Fatal(err)
	}
	defer executor.Close()
	driver := kernel.NewExecutionDriver(svc, executor)
	if err := driver.StartEffect(ctx, effect); err != nil {
		t.Fatal(err)
	}
	reconcile, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		if err := driver.ReconcileRun(reconcile, run.ID, false); err != nil {
			t.Fatal(err)
		}
		attempts, err := state.Attempts(reconcile, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(attempts) == 1 && attempts[0].Status == domain.AttemptExited {
			break
		}
		select {
		case <-reconcile.Done():
			t.Fatal(reconcile.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := kernel.NewCandidateDriver(svc, candidate.New(evidence, source, nil)).Capture(ctx, claim.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	if sourceMode == "source_dirty" {
		current, err := state.ReadRun(ctx, run.ID)
		if err != nil || current.Status != domain.RunWaiting {
			t.Fatalf("dirty inquiry not paused: %+v %v", current, err)
		}
		if err := svc.AcceptInquiry(ctx, claim.Step.ID); err == nil {
			t.Fatal("mutated readonly source accepted")
		}
		budget, err := state.ReadBudget(ctx, run.ID)
		if err != nil || budget.Spent != 1 {
			t.Fatal("dirty source triggered extra AI work", err)
		}
		if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.FinishRun(ctx, run.ID); err != nil {
			t.Fatal(err)
		}
		w, err := state.ReadWorkspace(ctx, "stable:p")
		if err != nil || w.Reservation != "blocked" {
			t.Fatal("dirty shared view became reusable", err)
		}
		if data, err := os.ReadFile(filepath.Join(w.Path, "unexpected.txt")); err != nil || string(data) != "keep this progress" {
			t.Fatal("readonly violation discarded", err)
		}
		return
	}
	if withSource {
		result, err := state.ReadCandidate(ctx, claim.Step.ID)
		if err != nil {
			current, _ := state.ReadRun(ctx, run.ID)
			attempts, _ := state.Attempts(ctx, run.ID)
			var report domain.ArtifactRef
			if len(attempts) > 0 {
				state.Transact(ctx, func(tx ports.StateTx) error {
					var e error
					report, e = tx.ReadArtifact(ctx, attempts[0].OutputRef)
					return e
				})
			}
			output, _ := evidence.Read(ctx, report)
			t.Fatalf("source candidate missing: %v; run=%s/%s report=%s", err, current.Status, current.WaitReason, output)
		}
		raw, err := evidence.Read(ctx, result.Manifest)
		if err != nil || !strings.Contains(string(raw), pinned.OID) || !strings.Contains(string(raw), pinned.Ref) {
			t.Fatal("answer omitted source evidence", err)
		}
	}
	if err := svc.AcceptInquiry(ctx, claim.Step.ID); err != nil {
		t.Fatal(err)
	}
	done, err := svc.FinishRun(ctx, run.ID)
	if err != nil || done.Status != domain.RunDone {
		t.Fatalf("compiled answer completion: %+v %v", done, err)
	}
	if withSource {
		w, err := state.ReadWorkspace(ctx, "stable:p")
		if err != nil || w.Reservation != "free" {
			t.Fatalf("stable lease retained: %+v %v", w, err)
		}
		if _, err := os.Stat(w.Path); err != nil {
			t.Fatal("shared source removed", err)
		}
	}
	finalizer := kernel.NewFinalizationDriver(svc, executor)
	finalized, err := finalizer.Advance(ctx, run.ID)
	if err != nil || finalized.Status != "complete" {
		t.Fatalf("answer runtime not finalized: %+v %v", finalized, err)
	}
	resources, err := state.Resources(ctx, run.ID)
	if err != nil || len(resources) != 1 || resources[0].State != "removed" {
		t.Fatalf("runtime inventory: %+v %v", resources, err)
	}
	if _, err := os.Stat(resources[0].Runtime.Path); !os.IsNotExist(err) {
		t.Fatalf("runtime directory remains: %v", err)
	}
	if err := evidence.Verify(ctx, finalized.Manifest); err != nil {
		t.Fatal(err)
	}
	if _, err := finalizer.Advance(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	currentBudget, err := state.ReadBudget(ctx, run.ID)
	if err != nil || currentBudget.Spent != 1 {
		t.Fatalf("cleanup spent AI budget: %+v %v", currentBudget, err)
	}
}

func TestExecutionBindingAndDecisionAnswerSurviveFreshInput(t *testing.T) {
	compiler, store, run, cap, _ := fixture(t)
	ctx := context.Background()
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "step", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}, Role: "reader", Purpose: "work"}
	ref, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, store, ref.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Binding == nil || loaded.Manifest.Binding.PlanHash != plan.ContractHash || loaded.Manifest.Binding.StepID != "step" {
		t.Fatal("execution omitted plan/step binding")
	}
	scope.Purpose = "decision_resume"
	scope.Previous = &domain.Attempt{ID: "previous", RunID: run.ID, StepID: "step", PlanRevision: 1, Status: domain.AttemptExited, CleanupComplete: true, OutputRef: "previous-report"}
	scope.Decision = &domain.Decision{ID: "decision", RunID: run.ID, StepID: "step", PlanRevision: 1, AttemptID: "previous", Status: "answered", Details: domain.DecisionDetails{Question: "Which behavior?", Options: []string{"A", "B"}, Impact: "API response changes"}, Answer: "Use B", ProgressRef: "batch:analysis-1"}
	resumed, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = contextassembly.Load(ctx, store, resumed.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	if resumed == ref || loaded.Manifest.SummaryKind != "decision" || loaded.Manifest.Binding.Purpose != "decision_resume" || !strings.Contains(string(loaded.Prompt), "Use B") || !strings.Contains(string(loaded.Prompt), "batch:analysis-1") {
		t.Fatal("fresh input lost decision continuation")
	}
	scope.Decision.RunID = "another-run"
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("foreign decision attached")
	}
	if err := planning.New(store, nil).Verify(ctx, ref.Manifest); err != nil {
		t.Fatalf("historical evidence depends on currently installed adapter: %v", err)
	}
}

func TestEvaluatorInputUsesPlanHashAndCannotBorrowAnotherBatch(t *testing.T) {
	_, store, run, cap, _ := fixture(t)
	ctx := context.Background()
	raw, err := store.Read(ctx, run.TrustSources[0].Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var settings domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &settings); err != nil {
		t.Fatal(err)
	}
	w := &settings.Workflows[0]
	w.Name = "quick-code"
	w.BudgetCalls = 4
	w.GateReserve = 2
	w.Roles[0].Mode = "work"
	for _, name := range []string{"reviewer-a", "reviewer-b"} {
		p := w.Roles[0]
		p.Role = name
		p.Mode = "evaluate"
		p.ReportSchema = "evaluation-v2"
		w.Roles = append(w.Roles, p)
	}
	w.Steps[0].Mutable = true
	w.Steps[0].RequiredRoles = []string{"reviewer-a", "reviewer-b"}
	w.Steps[0].Checks = []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", Required: true, TimeoutMillis: 1000, DefinitionHash: "approved-test"}}
	run.TrustSources[0].Snapshot = save(t, store, settings)
	run.Request.Goal = domain.GoalValidated
	run.InputHash = run.Request.Hash()
	cap.ReportSchemas = append(cap.ReportSchemas, "evaluation-v2")
	compiler := planning.New(store, []domain.ExecutorCapability{cap})
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"main.go"}}, "lean", "w")
	if err != nil {
		t.Fatal(err)
	}
	assessment := workflow.Assessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"main.go"}}
	unsupported := planning.New(store, []domain.ExecutorCapability{cap}, planning.WithCheckCommands([]string{}))
	if _, err := unsupported.Compile(ctx, run, assessment, "lean", "w"); err == nil {
		t.Fatal("unregistered check reached execution plan")
	}
	supported := planning.New(store, []domain.ExecutorCapability{cap}, planning.WithCheckCommands([]string{"go"}))
	if _, err := supported.Compile(ctx, run, assessment, "lean", "w"); err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "candidate"}}
	scope := domain.InputScope{Run: run, Plan: plan, Step: domain.Step{ID: "step", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}, Role: "reviewer-a", Purpose: "evaluate", Generation: 2,
		Batch: &domain.EvaluationBatch{ID: "batch", RunID: run.ID, StepID: "step", PlanRevision: 1, Generation: 2, Target: target, ContractHash: plan.ContractHash, Roles: plan.Steps[0].RequiredRoles, Requirements: plan.Steps[0].Requirements, Checks: plan.Steps[0].Checks}}
	scope.Batch.Status = "checks"
	scope.Batch.CheckResults = []domain.CheckResult{{ID: "test", Target: target, DefinitionHash: "approved-test", Verdict: domain.Pass, Output: save(t, store, map[string]string{"check": "passed"})}}
	candidateManifest := save(t, store, map[string]string{"changes": "public candidate manifest"})
	candidateReport := save(t, store, map[string]string{"summary": "submitted worker result"})
	scope.Candidate = &domain.Candidate{StepID: "step", AttemptID: "worker", PlanRevision: 1, Generation: 2, Target: target, Manifest: candidateManifest, Report: candidateReport}
	ref, err := compiler.Prepare(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, store, ref.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.SummaryKind != "acceptance" || !strings.Contains(string(loaded.Prompt), candidateManifest.ID) || !strings.Contains(string(loaded.Prompt), "public candidate manifest") {
		t.Fatal("evaluator cannot inspect fixed candidate evidence")
	}
	savedCandidate := scope.Candidate
	scope.Candidate = nil
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("evaluation without candidate evidence accepted")
	}
	scope.Candidate = savedCandidate
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		t.Fatal(err)
	}
	if len(contract.DeclaredPaths) != 1 || contract.DeclaredPaths[0] != "main.go" || !strings.Contains(string(loaded.Prompt), "main.go") {
		t.Fatal("declared change scope missing from execution contract")
	}
	if loaded.Manifest.Binding.PlanHash != plan.ContractHash || loaded.Manifest.Binding.PlanHash == loaded.Manifest.Contract.ID || !loaded.Manifest.Target.Equal(target) {
		t.Fatal("evaluation contract/target identity is ambiguous")
	}
	// A repair sees the fixed failed batch, while its own execution binding is
	// a new worker Attempt, not an evaluator belonging to the old batch.
	failed := *scope.Batch
	failed.Status = "finished"
	failed.Result = domain.EvaluationResult{Result: domain.Fail, Reasons: []string{"check: test"}}
	checkOutput := save(t, store, map[string]string{"failure": "expected 2 items, received 1"})
	failed.CheckResults = []domain.CheckResult{{ID: "test", Target: target, DefinitionHash: "approved-test", Verdict: domain.Fail, Output: checkOutput}}
	repair := scope
	repair.Role = plan.Steps[0].Role
	repair.Purpose = "decision_resume"
	repair.Batch = nil
	repair.PreviousBatch = &failed
	repair.Step.CurrentBatchID = failed.ID
	repair.Previous = &domain.Attempt{ID: "worker", RunID: run.ID, StepID: "step", PlanRevision: 1, Status: domain.AttemptExited, CleanupComplete: true}
	repair.Decision = &domain.Decision{VerificationBatchID: failed.ID, ID: "repair", RunID: run.ID, StepID: "step", AttemptID: "worker", PlanRevision: 1, Status: "answered", Answer: "Fix the missing item", ProgressRef: "batch:" + failed.ID, Details: domain.DecisionDetails{Question: "Repair?", Options: []string{}, Impact: "Retry within existing scope"}}
	resumed, err := compiler.Prepare(ctx, repair)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := contextassembly.Load(ctx, store, resumed.Manifest, cap)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Manifest.Binding.BatchID != "" || !strings.Contains(string(restored.Prompt), "expected 2 items, received 1") || !strings.Contains(string(restored.Prompt), checkOutput.ID) {
		t.Fatal("repair lost failed evidence or borrowed evaluator authority")
	}
	repair.PreviousBatch = nil
	if _, err := compiler.Prepare(ctx, repair); err == nil {
		t.Fatal("missing failed batch accepted")
	}
	scope.Batch.RunID = "foreign"
	if _, err := compiler.Prepare(ctx, scope); err == nil {
		t.Fatal("foreign batch accepted")
	}
}
