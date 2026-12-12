//go:build darwin

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP(t *testing.T) {
	runAutomaticScenario(t, "dev-feature", false, true, false, "")
}

func daemonDevelopmentSettings() domain.WorkflowSettings {
	role := func(name, mode, schema, effort string) domain.RolePolicy {
		return domain.RolePolicy{Role: name, Mode: mode, Adapter: "local", Model: "fixture", Effort: effort, SessionPolicy: "fresh", ReportSchema: schema, RequiredSkills: []string{"base"}, ContextBudgetBytes: 65536, TimeoutMillis: 10000}
	}
	check := func(id, text, path string) domain.CheckSpec {
		return domain.CheckSpec{ID: id, Version: "1", Command: "content", Args: []string{"-qx", text, path}, Required: true, TimeoutMillis: 10000, DefinitionHash: "approved-" + id}
	}
	fastA, fastB, full := check("fast-a", "complete", "a.txt"), check("fast-b", "a=complete;b=complete", "b.txt"), check("full", "a=complete;b=complete", "b.txt")
	steps := []domain.WorkflowStep{}
	for _, item := range []struct {
		name, role string
		kind       domain.StepKind
	}{{"frame", "planner", domain.StepPlan}, {"blueprint", "planner", domain.StepPlan}, {"gate0", "planner", domain.StepGate}, {"slice", "worker", domain.StepWork}, {"checkpoint", "worker", domain.StepGate}, {"final", "worker", domain.StepGate}} {
		steps = append(steps, domain.WorkflowStep{Name: item.name, Kind: item.kind, Role: item.role, Mutable: item.name == "slice", Requirements: []string{item.name + " contract"}, RequiredRoles: []string{}, Checks: []domain.CheckSpec{}})
	}
	steps[0].Checks = []domain.CheckSpec{domain.FrameCheckSpec()}
	steps[1].Checks = []domain.CheckSpec{domain.BlueprintCheckSpec()}
	steps[2].RequiredRoles = []string{"plan-reviewer"}
	steps[5].RequiredRoles = []string{"reviewer-a", "reviewer-b"}
	steps[5].Checks = []domain.CheckSpec{full}
	return domain.WorkflowSettings{Name: "dev-feature", Version: "v2.4", Grade: "lean", BudgetCalls: 12, GateReserve: 2, Roles: []domain.RolePolicy{role("planner", "plan", "plan-v1", "high"), role("plan-reviewer", "evaluate", "evaluation-v2", "high"), role("worker", "work", "worker-v2", "low"), role("reviewer-a", "evaluate", "evaluation-v2", "high"), role("reviewer-b", "evaluate", "evaluation-v2", "high")}, Steps: steps, Development: &domain.DevelopmentSettings{Checks: []domain.CheckSpec{fastA, fastB, full}, MaxRecoveryAttempts: 2, BlueprintApprovalMode: "within_scope"}}
}

func daemonBlueprint(boundary domain.BlueprintBoundary) domain.Blueprint {
	b := domain.Blueprint{SchemaVersion: "blueprint-v1", RunID: boundary.RunID, PlanRevision: boundary.PlanRevision, Goals: []string{"two dependent file operations"}, NonGoals: []string{}, UnresolvedDecisions: []string{}, RecoveryAttempts: 2, FullChecks: []string{"full"}, FinalReviewScope: []string{"VR-a", "VR-b"}, CheckpointGroups: []domain.BlueprintCheckpoint{{ID: "pair", SliceIDs: []string{"a", "b"}, Checks: []string{"full"}, RecoveryScope: []string{"b"}}}}
	for _, id := range []string{"a", "b"} {
		deps := []string{}
		checkpoint := ""
		if id == "b" {
			deps = []string{"a"}
			checkpoint = "pair"
		}
		b.AcceptanceRequirements = append(b.AcceptanceRequirements, domain.BlueprintRequirement{ID: "VR-" + id, Expectation: "file " + id + " has the expected content", EvidenceKind: "check"})
		b.Slices = append(b.Slices, domain.BlueprintSlice{ID: id, Goal: "write " + id, Paths: []string{id + ".txt"}, DependsOn: deps, DoneConditions: []domain.BlueprintCondition{{VRID: "VR-" + id, Expectation: "expected content", Checks: []string{"fast-" + id}}}, VRIDs: []string{"VR-" + id}, FastChecks: []string{"fast-" + id}, CheckpointAfter: checkpoint})
	}
	return b
}

type developmentPrompt struct {
	PlanningTask *struct {
		Boundary       domain.BlueprintBoundary `json:"boundary"`
		ArtifactSchema string                   `json:"artifact_schema"`
	} `json:"planning_task"`
	DevelopmentTask *struct {
		Slice    *domain.BlueprintSlice `json:"slice"`
		Recovery *struct {
			Failure      domain.GateFailure      `json:"failure"`
			RepairSlices []domain.BlueprintSlice `json:"repair_slices"`
		} `json:"recovery"`
	} `json:"development_task"`
	Original    string               `json:"original"`
	Corrections []domain.Correction  `json:"corrections"`
	Candidate   domain.Candidate     `json:"candidate"`
	Checks      []domain.CheckResult `json:"checks"`
	Evidence    []struct {
		Ref  domain.ArtifactRef `json:"ref"`
		Text string             `json:"text"`
	} `json:"evidence"`
}

func readDevelopmentPrompt(t *testing.T, prompt []byte, prefix string, out any) {
	t.Helper()
	rows := strings.Split(string(prompt), "\n")
	for i, row := range rows {
		if tail, ok := strings.CutPrefix(row, prefix); ok {
			if strings.HasPrefix(prefix, "Explicit progress/") {
				var raw string
				if i+1 >= len(rows) {
					t.Fatal("missing summary")
				}
				if err := json.Unmarshal([]byte(rows[i+1]), &raw); err != nil {
					t.Fatal(err)
				}
				tail = raw
			}
			if err := json.Unmarshal([]byte(tail), out); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("missing prompt field", prefix)
}

func runDevelopmentProvider(t *testing.T, prompt []byte, value func(string) string) {
	t.Helper()
	var policy domain.RolePolicy
	readDevelopmentPrompt(t, prompt, "Role policy: ", &policy)
	var binding domain.ExecutionBinding
	readDevelopmentPrompt(t, prompt, "Execution binding: ", &binding)
	var summary developmentPrompt
	readDevelopmentPrompt(t, prompt, "Explicit progress/evidence summary (", &summary)
	var report any
	switch policy.Mode {
	case "plan":
		if value("-s") != "read-only" || summary.PlanningTask == nil {
			t.Fatal("planning authority")
		}
		boundary := summary.PlanningTask.Boundary
		var body any = daemonBlueprint(boundary)
		if strings.Contains(summary.PlanningTask.ArtifactSchema, `"frame-v1"`) {
			body = domain.Frame{SchemaVersion: "frame-v1", RunID: boundary.RunID, PlanRevision: boundary.PlanRevision, Goals: []string{"two dependent file operations"}, AcceptanceCriteria: []string{"both files contain expected content"}, Constraints: []string{}, UnresolvedDecisions: []string{}}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		report = domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "bounded proposal", ProgressRef: "proposal", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "json", Content: string(raw)}}
	case "work":
		if value("-s") != "workspace-write" || summary.DevelopmentTask == nil {
			t.Fatal("worker authority")
		}
		task := summary.DevelopmentTask
		id := ""
		repair := task.Recovery != nil
		if repair {
			if len(task.Recovery.RepairSlices) != 1 || task.Recovery.Failure.Result.Result != domain.Fail {
				t.Fatal("repair lacks bounded failure", task)
			}
			id = task.Recovery.RepairSlices[0].ID
		} else if task.Slice != nil {
			id = task.Slice.ID
		}
		text := "complete\n"
		if id == "b" {
			a, err := os.ReadFile(filepath.Join(value("-C"), "a.txt"))
			if err != nil || string(a) != "complete\n" {
				t.Fatal("accepted a lost", string(a), err)
			}
			text = "broken\n" // A real committed failure; only the recovery Attempt repairs it.
			if repair {
				text = "a=" + strings.TrimSpace(string(a)) + ";b=complete\n"
			}
		} else if id != "a" || repair {
			t.Fatal("unexpected or reissued slice", id, repair)
		}
		file := id + ".txt"
		if err := os.WriteFile(filepath.Join(value("-C"), file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"add", file}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "-c", "commit.gpgsign=false", "commit", "-m", "slice " + id}} {
			cmd := exec.Command("/usr/bin/git", args...)
			cmd.Dir = value("-C")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(string(out), err)
			}
		}
		report = domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "committed bounded slice", ProgressRef: "committed", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}}
	case "evaluate":
		report = developmentEvaluation(t, prompt, value, policy, binding, summary)
	default:
		t.Fatal("unsupported fixture role", policy)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(value("-o"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":4}}`)
	os.Exit(0)
}

func developmentEvaluation(t *testing.T, prompt []byte, value func(string) string, policy domain.RolePolicy, binding domain.ExecutionBinding, summary developmentPrompt) domain.Report {
	t.Helper()
	if value("-s") != "read-only" {
		t.Fatal("evaluation authority")
	}
	var target domain.Target
	readDevelopmentPrompt(t, prompt, "Frozen target: ", &target)
	var requirements []string
	readDevelopmentPrompt(t, prompt, "Acceptance requirements: ", &requirements)
	if !summary.Candidate.Target.Equal(target) {
		t.Fatal("wrong evaluation target")
	}
	refs := []string{summary.Candidate.Manifest.ID}
	if target.Kind == domain.TargetArtifact {
		found := false
		for _, entry := range summary.Evidence {
			if entry.Ref.ID == target.Artifact.ID {
				var blueprint domain.Blueprint
				if err := json.Unmarshal([]byte(entry.Text), &blueprint); err != nil || len(blueprint.Slices) != 2 || blueprint.RunID != binding.RunID {
					t.Fatal("missing fixed Blueprint", blueprint, err)
				}
				found = true
				refs = append(refs, entry.Ref.ID)
			}
		}
		if !found {
			t.Fatal("Gate 0 did not receive public artifact")
		}
	} else {
		for file, want := range map[string]string{"a.txt": "complete\n", "b.txt": "a=complete;b=complete\n"} {
			data, err := os.ReadFile(filepath.Join(value("-C"), file))
			if err != nil || string(data) != want {
				t.Fatal("final integration incorrect", file, string(data), err)
			}
		}
		if len(summary.Checks) != 1 || summary.Checks[0].Verdict != domain.Pass || !summary.Checks[0].Target.Equal(target) {
			t.Fatal("final check not bound", summary.Checks)
		}
		refs = append(refs, summary.Checks[0].Output.ID)
	}
	return domain.Report{Comparison: &domain.IntentComparison{Original: summary.Original, Answers: func() []string {
		a := []string{}
		for _, d := range summary.Corrections {
			a = append(a, d.Answer)
		}
		return a
	}(), Batch: binding.BatchID, Producer: summary.Candidate.AttemptID, Observed: refs[len(refs)-1], Assessment: "Fixture inspected the frozen artifact or checked the requested file contents against the accepted target."}, SchemaVersion: "v2", Role: policy.Role, Target: target, ContractHash: binding.PlanHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: requirements, Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: refs}
}

func assertDevelopmentRetired(t *testing.T, ctx context.Context, runtime *daemonRuntime, config RuntimeConfig, repo string, id domain.RunID) {
	t.Helper()
	run, err := runtime.store.ReadRun(ctx, id)
	if err != nil || run.PlanRevision != 3 {
		t.Fatal("recovery did not retain Run identity", run, err)
	}
	attempts, err := runtime.store.Attempts(ctx, id)
	if err != nil || len(attempts) != 8 {
		t.Fatal("extra or missing model calls", len(attempts), err)
	}
	counts := map[string]int{}
	for _, a := range attempts {
		counts[a.Role]++
		if a.Status != domain.AttemptExited || !a.CleanupComplete {
			t.Fatal("uncollected process", a)
		}
	}
	if counts["planner"] != 2 || counts["worker"] != 3 || counts["plan-reviewer"] != 1 || counts["reviewer-a"] != 1 || counts["reviewer-b"] != 1 {
		t.Fatal("wrong workflow calls", counts)
	}
	if err := runtime.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, err := tx.ReadSteps(ctx, id, 2)
		if err != nil {
			return err
		}
		if len(prior) != 4 || prior[0].Status != domain.StepAccepted || prior[1].Status != domain.StepRejected {
			t.Fatal("failed history or accepted progress replaced", prior)
		}
		current, err := tx.ReadPlan(ctx, id, 3)
		if err != nil {
			return err
		}
		if current.Plan.Recovery == nil || current.Plan.Recovery.OriginStep != "slice:b" || len(current.Plan.Steps) != 3 {
			t.Fatal("recovery reissued unrelated work", current.Plan)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	resources, err := runtime.store.Resources(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	captures := 0
	for _, r := range resources {
		if r.Kind == "worktree" {
			if _, err := os.Stat(r.Worktree.Path); !os.IsNotExist(err) {
				t.Fatal("worktree remains", err)
			}
			if r.State != "retiring" {
				t.Fatal(r)
			}
		} else {
			captures++
			if r.State != "removed" {
				t.Fatal("runtime remains", r)
			}
		}
	}
	if captures != 13 {
		t.Fatal("missing attempt/check resource cleanup", captures)
	} // 8 Attempts + 5 process checks; native checks spawn nothing.
	entries, err := os.ReadDir(filepath.Join(config.StateDir, "processes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "retired" {
			t.Fatal("capture remains", entry.Name())
		}
	}
	data, err := os.ReadFile(filepath.Join(repo, "source.txt"))
	if err != nil || !bytes.Equal(data, []byte("fixed source answer")) {
		t.Fatal("user checkout changed", string(data), err)
	}
}

func assertDevelopmentResult(t *testing.T, ctx context.Context, runtime *daemonRuntime, result kernel.ValidatedResult) {
	t.Helper()
	if len(result.Verification.Roles) != 2 {
		t.Fatal("final A/B missing", result.Verification)
	}
	if err := runtime.store.Transact(ctx, func(tx ports.StateTx) error {
		step, err := tx.ReadStep(ctx, result.Candidate.StepID)
		if err != nil {
			return err
		}
		if step.Spec.Kind != domain.StepGate || step.Spec.Name != "final" || step.CurrentAttemptID != "" || step.CurrentBatchID != result.Verification.ID {
			t.Fatal("intermediate result presented as final", step)
		}
		producer, err := tx.ReadAttempt(ctx, result.Candidate.AttemptID)
		if err != nil {
			return err
		}
		if producer.StepID == step.ID || producer.BatchID != "" || producer.PlanRevision != 3 {
			t.Fatal("gate invented a producer", producer)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
