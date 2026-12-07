package planning_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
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
		Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"core"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}},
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
	loaded, err := contextassembly.Load(ctx, store, input, cap)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"원문 payload", "attachment-1", "message-1", "Preserve sources."} {
		if !strings.Contains(string(loaded.Prompt), part) {
			t.Fatalf("request or skill lost: %s", part)
		}
	}
	if err := compiler.Verify(ctx, input); err != nil {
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
	compiler, evidence, run, cap, _ := fixture(t)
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
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(state, kernel.WithExecutionInputs(compiler))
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
	if !strings.Contains(string(loaded.Prompt), "message-1") {
		t.Fatal("kernel claim lost intake body")
	}
	budget, err := state.ReadBudget(ctx, run.ID)
	if err != nil || budget.Reserved != 1 {
		t.Fatalf("claim budget: %+v %v", budget, err)
	}
}
