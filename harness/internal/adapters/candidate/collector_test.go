package candidate_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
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

type observedSource struct {
	dirty   bool
	changed []string
	working []string
	calls   int
	move    bool
}

func (s *observedSource) Inspect(_ context.Context, r domain.Resource) (gitadapter.Snapshot, error) {
	s.calls++
	oid := "head"
	if s.move && s.calls > 1 {
		oid = "moved"
	}
	return gitadapter.Snapshot{Path: r.Worktree.Path, CommonDir: r.Worktree.CommonDir, Branch: r.Worktree.Branch, OID: oid, Dirty: s.dirty, ChangedPaths: s.working}, nil
}
func (s *observedSource) ChangedPaths(context.Context, string, string, string) ([]string, error) {
	return s.changed, nil
}
func fixture(t *testing.T, code bool, requestedGoals ...domain.CompletionGoal) (*evidencefs.Store, domain.CandidateCapture) {
	t.Helper()
	ctx := context.Background()
	store, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"core/SKILL.md": {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nPreserve evidence.\n")}}))
	if err != nil {
		t.Fatal(err)
	}
	skillSource, err := catalog.SaveSnapshot(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	role := domain.RolePolicy{Role: "worker", Mode: "inquiry", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"core"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{role}, Steps: []domain.WorkflowStep{{Name: "work", Kind: domain.StepWork, Role: "worker", Requirements: []string{"satisfy-request"}, Checks: []domain.CheckSpec{}, RequiredRoles: []string{}}}}}}
	assessment := workflow.Assessment{Intent: "inquiry", RequirementsClear: true}
	goal := domain.GoalAnswer
	var wid domain.WorkspaceID
	if code {
		w := &settings.Workflows[0]
		w.Name = "quick-code"
		w.BudgetCalls = 4
		w.GateReserve = 2
		w.Roles[0].Mode = "work"
		w.Steps[0].Mutable = true
		w.Steps[0].RequiredRoles = []string{"a", "b"}
		w.Steps[0].Checks = []domain.CheckSpec{{ID: "test", Version: "1", Command: "go", TimeoutMillis: 1000, Required: true, DefinitionHash: "trusted"}}
		for _, name := range []string{"a", "b"} {
			p := role
			p.Role = name
			p.Mode = "evaluate"
			p.ReportSchema = "evaluation-v2"
			w.Roles = append(w.Roles, p)
		}
		assessment = workflow.Assessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"allowed.go"}}
		goal = domain.GoalValidated
		wid = "run:run"
	}
	if len(requestedGoals) > 0 {
		goal = requestedGoals[0]
	}
	request := domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Text: "request", Source: "cli", ExternalKey: "one", Goal: goal}
	run := domain.Run{ID: "run", Request: request, InputHash: request.Hash(), Status: domain.RunPlanning, PlanRevision: 1, TrustSources: []domain.TrustSourceRef{{Kind: "settings", Scope: "global", Generation: 1, Snapshot: save(t, store, settings)}, {Kind: "skills", Scope: "global", Generation: 1, Snapshot: skillSource}}}
	compiler := planning.New(store, []domain.ExecutorCapability{{Adapter: "local", Version: "1", Models: []string{"small"}, Efforts: []string{"low"}, ReportSchemas: []string{"worker-v2", "evaluation-v2"}, FreshSession: true}})
	plan, err := compiler.Compile(ctx, run, assessment, "lean", wid)
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunActive
	step := domain.Step{ID: "step", RunID: run.ID, PlanRevision: 1, Spec: plan.Steps[0]}
	generation := int64(0)
	if code {
		generation = 1
	}
	prepared, err := compiler.Prepare(ctx, domain.InputScope{Run: run, Step: step, Plan: plan, Role: "worker", Purpose: "work", Generation: generation})
	if err != nil {
		t.Fatal(err)
	}
	report := save(t, store, domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "done", ProgressRef: "result", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "markdown", Content: "Complete answer"}})
	a := domain.Attempt{ID: "attempt", RunID: run.ID, StepID: step.ID, PlanRevision: 1, Generation: generation, WorkspaceID: wid, Role: "worker", Purpose: "work", Status: domain.AttemptExited, CleanupComplete: true, InputRef: prepared.Manifest.ID, OutputRef: report.ID, Mutable: code}
	capture := domain.CandidateCapture{Run: run, Step: step, Plan: plan, Attempt: a, Input: prepared.Manifest, Report: report}
	if code {
		capture.Resource = &domain.Resource{ID: "workspace:run", OwnerRunID: run.ID, WorkspaceID: wid, Kind: "worktree", Ownership: "exclusive", State: "present", Worktree: domain.WorktreeSpec{Path: "/managed/run", RepoPath: "/repo", CommonDir: "/repo/.git", Branch: "refs/heads/codex/run", BaseOID: "base", OwnerToken: "known"}}
	}
	return store, capture
}
func TestActualInputAndReportProduceFrozenAnswerBody(t *testing.T) {
	store, request := fixture(t, false)
	ctx := context.Background()
	collector := candidate.New(store, nil, nil)
	result, err := collector.Capture(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := store.Read(ctx, result.Body)
	if err != nil || string(body) != "Complete answer" || result.Target.Artifact.ID != result.Body.ID || !result.OwnershipKnown {
		t.Fatalf("answer not preserved: %+v %v", result, err)
	}
	request.Attempt.StepID = "another"
	if _, err := collector.Capture(ctx, request); err == nil {
		t.Fatal("input from another step accepted")
	}
}
func TestScopeDirtyAndConcurrentChangeCannotBecomeAcceptedCandidate(t *testing.T) {
	for _, kind := range []string{"clean", "dirty", "outside", "changed_during_capture", "invalid_report", "dirty_outside", "invalid_report_outside", "dirty_unknown_paths"} {
		t.Run(kind, func(t *testing.T) {
			store, request := fixture(t, true)
			source := &observedSource{changed: []string{"allowed.go"}, dirty: kind == "dirty" || kind == "dirty_outside" || kind == "dirty_unknown_paths", move: kind == "changed_during_capture"}
			if source.dirty {
				source.working = []string{"allowed.go"}
			}
			if kind == "dirty_outside" {
				source.working = append(source.working, "outside.go")
			}
			if kind == "dirty_unknown_paths" {
				source.working = nil
			}
			if kind == "outside" || kind == "invalid_report_outside" {
				source.changed = append(source.changed, "outside.go")
			}
			if kind == "invalid_report" || kind == "invalid_report_outside" {
				request.Report = save(t, store, map[string]string{"summary": "incomplete"})
				request.Attempt.OutputRef = request.Report.ID
			}
			result, err := candidate.New(store, source, source).Capture(context.Background(), request)
			switch kind {
			case "clean":
				if err != nil || !result.Manifest.Valid() || result.Target.Commit.OID != "head" {
					t.Fatalf("valid candidate: %+v %v", result, err)
				}
			case "dirty":
				if err != nil || !result.Dirty || result.Manifest.Valid() {
					t.Fatal("dirty result became fixed candidate")
				}
			case "outside", "dirty_outside", "invalid_report_outside", "dirty_unknown_paths":
				if err != nil || result.OwnershipKnown || result.Manifest.Valid() {
					t.Fatal("scope expansion accepted")
				}
			case "changed_during_capture":
				if err == nil {
					t.Fatal("concurrent candidate mutation ignored")
				}
			case "invalid_report":
				if err != nil || result.Report.Valid() || result.Manifest.Valid() {
					t.Fatal("malformed report counted as completed")
				}
			}
		})
	}
}
