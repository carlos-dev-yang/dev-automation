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
)

// Separate real OS helper invocation for each worker/evaluator; it examines the
// supplied source and public evidence. No production branch knows this fixture.
func runMutationProvider(t *testing.T, prompt []byte, value func(string) string) {
	t.Helper()
	line := func(prefix string, out any) {
		t.Helper()
		for _, row := range strings.Split(string(prompt), "\n") {
			if tail, ok := strings.CutPrefix(row, prefix); ok {
				if err := json.Unmarshal([]byte(tail), out); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("missing %s", prefix)
	}
	var policy domain.RolePolicy
	line("Role policy: ", &policy)
	file, content := "source.txt", "changed source answer\n"
	if bytes.Contains(prompt, []byte("skill-candidate-fixture")) {
		file, content = "skills/example/SKILL.md", improvementSkillAfter
		if !bytes.Contains(prompt, []byte("clarify bounded work")) {
			t.Fatal("approved proposal missing")
		}
		if _, err := os.ReadFile(filepath.Join(value("-C"), "SKILL_AUTHORING_GUIDE.md")); err != nil {
			t.Fatal(err)
		}
	}
	var report any
	if policy.Mode == "work" {
		if os.Getenv("HARNESS_REPAIR_FIXTURE") != "" {
			var binding domain.ExecutionBinding
			line("Execution binding: ", &binding)
			switch binding.Purpose {
			case "work":
				content = "defective answer\n"
			case "repair":
				if !bytes.Contains(prompt, []byte("check: content")) {
					t.Fatal("failed check missing")
				}
			default:
				t.Fatal(binding.Purpose)
			}
		}
		if value("-s") != "workspace-write" {
			t.Fatal("worker mode")
		}
		if err := os.WriteFile(filepath.Join(value("-C"), file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if helper := os.Getenv("HARNESS_ADVISORY_HELPER"); helper != "" {
			cmd := exec.Command(helper, os.Args[1:]...)
			cmd.Env = append(os.Environ(), "HARNESS_ADVISORY_ONLY=1")
			cmd.Stdin = bytes.NewReader(prompt)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal("advisory MCP", string(out), err)
			}
		}
		for _, args := range [][]string{{"add", file}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "-c", "commit.gpgsign=false", "commit", "-m", "update source"}} {
			cmd := exec.Command("/usr/bin/git", args...)
			cmd.Dir = value("-C")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(string(out), err)
			}
		}
		report = domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "updated source", ProgressRef: "committed", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}}
	} else {
		if policy.Mode != "evaluate" || value("-s") != "read-only" {
			t.Fatal("evaluator mode")
		}
		data, err := os.ReadFile(filepath.Join(value("-C"), file))
		if err != nil || string(data) != content {
			t.Fatal("wrong candidate", err)
		}
		var target domain.Target
		line("Frozen target: ", &target)
		var binding domain.ExecutionBinding
		line("Execution binding: ", &binding)
		var requirements []string
		line("Acceptance requirements: ", &requirements)
		marker := []byte("Explicit progress/evidence summary (acceptance):\n")
		_, tail, ok := bytes.Cut(prompt, marker)
		if !ok {
			t.Fatal("no acceptance evidence")
		}
		var summaryText string
		if err := json.Unmarshal(bytes.SplitN(tail, []byte("\n"), 2)[0], &summaryText); err != nil {
			t.Fatal(err)
		}
		var summary struct {
			Original    string               `json:"original"`
			Corrections []domain.Correction  `json:"corrections"`
			Candidate   domain.Candidate     `json:"candidate"`
			Checks      []domain.CheckResult `json:"checks"`
			Evidence    []struct {
				Ref  domain.ArtifactRef `json:"ref"`
				Text string             `json:"text"`
			} `json:"evidence"`
		}
		if err := json.Unmarshal([]byte(summaryText), &summary); err != nil {
			t.Fatal(err)
		}
		if !summary.Candidate.Target.Equal(target) || len(summary.Evidence) != 2 || len(summary.Checks) != 1 || summary.Checks[0].Verdict != domain.Pass {
			t.Fatal("unverified input")
		}
		report = domain.Report{Comparison: &domain.IntentComparison{Original: summary.Original, Answers: func() []string {
			a := []string{}
			for _, d := range summary.Corrections {
				a = append(a, d.Answer)
			}
			return a
		}(), Batch: binding.BatchID, Producer: summary.Candidate.AttemptID, Observed: summary.Checks[0].Output.ID, Assessment: "Fixture inspected the frozen artifact or checked the requested file contents against the accepted target."}, SchemaVersion: "v2", Role: policy.Role, Target: target, ContractHash: binding.PlanHash, Result: domain.Pass, Coverage: domain.Coverage{Reviewed: requirements, Unreviewed: []string{}}, Findings: []domain.Finding{}, EvidenceRefs: []string{summary.Candidate.Manifest.ID, summary.Checks[0].Output.ID}}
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
func assertMutationRetired(t *testing.T, ctx context.Context, runtime *daemonRuntime, config RuntimeConfig, repo string, id domain.RunID, workflow string, advisory bool) {
	t.Helper()
	if workflow == "dev-feature" {
		assertDevelopmentRetired(t, ctx, runtime, config, repo, id)
		return
	}
	attempts, err := runtime.store.Attempts(ctx, id)
	expected := 3
	if workflow == "quick-document" {
		expected = 2
	}
	members := expected - 1
	repairs := 0
	if os.Getenv("HARNESS_REPAIR_FIXTURE") != "" {
		repairs = 1
		expected++
	}
	if err != nil || len(attempts) != expected {
		t.Fatal(attempts, err)
	}
	seenBatches := map[string]bool{}
	for _, a := range attempts {
		if a.BatchID != "" && !seenBatches[a.BatchID] {
			batch, err := runtime.store.ReadBatch(ctx, a.BatchID)
			if err != nil || batch.Status != "finished" || batch.Result.Result != domain.Pass || len(batch.Members) != members || len(batch.CheckResults) != 1 {
				t.Fatal(batch, err)
			}
			seenBatches[a.BatchID] = true
		}
		if !a.Usage.ElapsedMillis.Known || !a.Usage.InputTokens.Known || a.Usage.InputTokens.Value != 12 || a.Usage.OutputTokens.Value != 4 || a.Usage.CostMicros.Known {
			t.Fatal("observed usage lost or invented", a.Usage)
		}
		if !a.CleanupComplete || a.Status != domain.AttemptExited {
			t.Fatal(a)
		}
	}
	if len(seenBatches) != 1 {
		t.Fatal("verification not connected", seenBatches)
	}
	resources, err := runtime.store.Resources(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, resource := range resources {
		if resource.Kind == "worktree" {
			if _, err := os.Stat(resource.Worktree.Path); !os.IsNotExist(err) {
				t.Fatal("worktree remains", err)
			}
			if resource.State != "retiring" {
				t.Fatal(resource)
			} // branch kept until actual integration
		} else {
			count++
			if resource.State != "removed" {
				t.Fatal("runtime remains", resource)
			}
		}
	}
	expectedCaptures := expected + 1 + repairs
	if advisory {
		expectedCaptures++
	}
	if count != expectedCaptures {
		t.Fatal("missing execution/check ownership", count)
	}
	data, err := os.ReadFile(filepath.Join(repo, "source.txt"))
	if err != nil || string(data) != "fixed source answer" {
		t.Fatal("stable source changed", string(data), err)
	}
	entries, err := os.ReadDir(filepath.Join(config.StateDir, "processes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "retired" {
			t.Fatal("capture remains", entry.Name())
		}
	}
}
