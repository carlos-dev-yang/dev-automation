//go:build darwin

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

const improvementSkillBefore = "---\nname: example\ndescription: Example bounded work\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nAmbiguous old rule.\n"
const improvementSkillAfter = "---\nname: example\ndescription: Example bounded work\nmetadata:\n  status: official\n  version: '1.1'\n  scopes: [core]\n---\nClarified bounded rule.\n"

func TestDaemonImprovementCandidateValidatesAndChargesParentWithoutPublishing(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "rd-harness")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/rd-harness")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	setup := func(config *RuntimeConfig, repo string) {
		config.CheckCommands["skills.validate"] = CheckCommandConfig{Executable: binary}
		guide, err := os.ReadFile("../../../SKILL_AUTHORING_GUIDE.md")
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{"skills/example/SKILL.md": []byte(improvementSkillBefore), "SKILL_AUTHORING_GUIDE.md": guide}
		for name, data := range files {
			file := filepath.Join(repo, name)
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, args := range [][]string{{"add", "skills", "SKILL_AUTHORING_GUIDE.md"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "-c", "commit.gpgsign=false", "commit", "-m", "add actual validator and synthetic skill"}} {
			cmd := exec.Command("/usr/bin/git", args...)
			cmd.Dir = repo
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(string(out), err)
			}
		}
	}
	runAutomaticScenarioWithSetup(t, "quick-document", false, true, false, "", setup, func(ctx context.Context, runtime *daemonRuntime, client *protocol.Client, original kernel.ValidatedResult) {
		admin := func(action string, req api.AdminRequest, out any) {
			t.Helper()
			req.SchemaVersion = "v2"
			response, err := client.Admin(ctx, action, req)
			if err != nil || response.Error != nil {
				t.Fatal(action, response, err)
			}
			if out != nil {
				decodeResult(t, response, out)
			}
		}
		parent, err := runtime.store.ReadRun(ctx, original.RunID)
		if err != nil {
			t.Fatal(err)
		}
		before, err := runtime.store.ReadBudget(ctx, parent.ID)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := domain.EncodeStrict(domain.FeedbackBody{RunID: parent.ID, Category: "skill", Summary: "synthetic rule ambiguity", Details: "fixture asks for a bounded correction", ClaimedEvidenceRefs: []string{}})
		response, err := client.Invoke(ctx, "report", api.Request{SchemaVersion: "v2", ProjectID: "project", CommandID: "improvement-feedback", Payload: body})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var feedback domain.FeedbackRecord
		decodeResult(t, response, &feedback)
		var finding domain.EvolutionFinding
		admin("triage-feedback", api.AdminRequest{Evolution: &api.EvolutionRequest{ID: feedback.ID}}, &finding)
		review := domain.FindingReviewCommand{CommandID: "confirmed-fixture", ExpectedVersion: finding.Version, Disposition: "confirmed", Cause: "skill", Hypotheses: []domain.CauseHypothesis{{Cause: "skill", Reason: "synthetic ambiguity"}}, Evidence: []domain.ArtifactRef{original.Candidate.Report}, Severity: domain.Medium, AffectedScope: []string{"skills/example"}, Reason: "fixture human review; source report is evidence linkage, not causal proof"}
		var reviewed domain.FindingReview
		admin("review-finding", api.AdminRequest{Evolution: &api.EvolutionRequest{ID: finding.ID, Review: &review}}, &reviewed)
		proposalCommand := domain.ImprovementProposalCommand{CommandID: "skill-candidate", Findings: []domain.FindingVersion{{ID: finding.ID, Version: reviewed.Result.Version}}, Kind: "skill", Paths: []string{"skills/example"}, Hypothesis: "clarify bounded work", ExpectedBenefit: "avoid ambiguity", MaxCalls: 4, Reason: "approve candidate, not publication"}
		var proposal domain.ImprovementProposal
		admin("propose-improvement", api.AdminRequest{Evolution: &api.EvolutionRequest{ProjectID: "project", Proposal: &proposalCommand}}, &proposal)
		ops, err := os.ReadFile("../../../skills/ops-skill-evolution/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		var skillRef domain.ArtifactRef
		admin("import-skills", api.AdminRequest{Skills: []skillset.PackageFile{{Skill: "ops-skill-evolution", Path: "SKILL.md", Data: ops}, {Skill: "base", Path: "SKILL.md", Data: []byte("---\nname: base\ndescription: Review the candidate against public evidence\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nCheck the stated requirement and observed validation.\n")}}}, &skillRef)
		admin("activate", api.AdminRequest{Activation: &domain.ActivationRequest{Kind: "skills", Scope: "global", Snapshot: skillRef, ExpectedGeneration: 1, ApprovalRef: "fixture-approval", Reason: "use actual improvement skill"}}, nil)
		settings := improvementFixtureSettings()
		var settingsRef domain.ArtifactRef
		admin("import-settings", api.AdminRequest{Settings: &settings}, &settingsRef)
		admin("activate", api.AdminRequest{Activation: &domain.ActivationRequest{Kind: "settings", Scope: "global", Snapshot: settingsRef, ExpectedGeneration: 1, ApprovalRef: "fixture-policy", Reason: "bounded skill candidate"}}, nil)
		payload, err := domain.EncodeStrict(api.UserGoal{Source: "cli", ExternalKey: "skill-candidate-fixture", RepoID: "repo", Text: "skill-candidate-fixture", Payload: "original payload", Goal: domain.GoalValidated, Improvement: &domain.ImprovementRequest{ProposalID: proposal.ID, Reason: "candidate only"}, BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "original cost envelope"}, Routing: &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"skills/example/SKILL.md"}, RiskFlags: []string{}}}})
		if err != nil {
			t.Fatal(err)
		}
		response, err = client.Invoke(ctx, "submit", api.Request{SchemaVersion: "v2", ProjectID: "project", CommandID: "skill-candidate-fixture", Payload: payload})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var receipt api.RunReceipt
		decodeResult(t, response, &receipt)
		parent, err = runtime.store.ReadRun(ctx, parent.ID)
		if err != nil {
			t.Fatal(err)
		}
		response, err = client.Control(ctx, "grant_budget", api.ControlRequest{SchemaVersion: "v2", RunID: parent.ID, BudgetGrant: &domain.BudgetGrantCommand{CommandID: "fund-improvement", ExpectedVersion: parent.Version, AdditionalCalls: 4, AdditionalModelTimeMillis: 40000, Reason: "explicit candidate allowance within original goal"}})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		status := waitImprovementCandidate(t, ctx, client, receipt.RunID)
		response, err = client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "result", RunID: receipt.RunID}})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var result kernel.ValidatedResult
		decodeResult(t, response, &result)
		if result.Verification.Result.Result != domain.Pass || len(result.Verification.CheckResults) != 1 || len(result.Verification.Members) != 2 {
			t.Fatal(result)
		}
		fs, err := evidencefs.Open(filepath.Join(runtime.config.StateDir, "artifacts"))
		if err != nil {
			t.Fatal(err)
		}
		defer fs.Close()
		log, err := fs.Read(ctx, result.Verification.CheckResults[0].Output)
		if err != nil {
			t.Fatal(err)
		}
		var capture struct {
			Stdout    []byte `json:"stdout"`
			ExitKnown bool   `json:"exit_known"`
			ExitCode  int    `json:"exit_code"`
		}
		if err := json.Unmarshal(log, &capture); err != nil {
			t.Fatal(err)
		}
		if !capture.ExitKnown || capture.ExitCode != 0 || !bytes.Contains(capture.Stdout, []byte("All skills passed validation")) {
			t.Fatal("actual validator evidence missing", string(log), err)
		}
		attempts, err := runtime.store.Attempts(ctx, receipt.RunID)
		if err != nil || len(attempts) != 3 {
			t.Fatal(attempts, err)
		}
		for _, a := range attempts {
			if !a.CleanupComplete {
				t.Fatal("execution resource not retired", a)
			}
		}
		after, err := runtime.store.ReadBudget(ctx, parent.ID)
		if err != nil {
			t.Fatal(err)
		}
		childBudget, err := runtime.store.ReadBudget(ctx, receipt.RunID)
		if err != nil {
			t.Fatal(err)
		}
		if after.Spent-before.Spent != 3 || childBudget.Spent != 3 || childBudget.Limit != 4 || after.Reserved != 0 || childBudget.Reserved != 0 {
			t.Fatal("shared settlement mismatch", before, after, childBudget)
		}
		project, err := runtime.store.ReadProject(ctx, "project")
		if err != nil {
			t.Fatal(err)
		}
		unchanged, err := os.ReadFile(filepath.Join(project.RepoPath, "skills/example/SKILL.md"))
		if err != nil || string(unchanged) != improvementSkillBefore {
			t.Fatal("candidate published into stable", string(unchanged), err)
		}
		response, err = client.Control(ctx, "integrate_local", api.ControlRequest{SchemaVersion: "v2", RunID: receipt.RunID, LocalIntegration: &domain.LocalIntegrationCommand{CommandID: "bypass-publication", ExpectedRunVersion: status.Run.Version, StableRef: project.StableRef, ExpectedStableOID: original.Candidate.Target.Commit.OID, CandidateOID: result.Candidate.Target.Commit.OID, Reason: "try ordinary FF"}})
		if err != nil || response.Error == nil || response.Error.Code != "unsupported" {
			t.Fatal("publication bypass", response, err)
		}
		if err := runtime.store.Transact(ctx, func(tx ports.StateTx) error {
			sources, err := tx.ActiveSources(ctx, "project")
			if err != nil {
				return err
			}
			for _, s := range sources {
				if s.Kind == "skills" && s.Snapshot != skillRef {
					return domain.ErrConflict
				}
			}
			return nil
		}); err != nil {
			t.Fatal("candidate activated without publication", err)
		}
	})
}

func improvementFixtureSettings() domain.SettingsSnapshot {
	role := domain.RolePolicy{Role: "director", Mode: "work", Adapter: "local", Model: "fixture", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"ops-skill-evolution"}, ContextBudgetBytes: 32768, TimeoutMillis: 10000}
	a, b := role, role
	a.RequiredSkills, b.RequiredSkills = []string{"base"}, []string{"base"}
	a.Role, a.Mode, a.ReportSchema = "reviewer-a", "evaluate", "evaluation-v2"
	b.Role, b.Mode, b.ReportSchema = "reviewer-b", "evaluate", "evaluation-v2"
	check := domain.CheckSpec{ID: "skill-validation", Version: "1", Command: "skills.validate", Args: []string{"validate-skills", "--skills-root", "skills"}, Required: true, TimeoutMillis: 10000, DefinitionHash: "actual-validator-fixture"}
	return domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{{Name: "quick-code", Version: "v2.4", Grade: "lean", BudgetCalls: 6, GateReserve: 2, Roles: []domain.RolePolicy{role, a, b}, Steps: []domain.WorkflowStep{{Name: "amend", Kind: domain.StepWork, Role: "director", Mutable: true, RequiredRoles: []string{"reviewer-a", "reviewer-b"}, Checks: []domain.CheckSpec{check}, Requirements: []string{"clarify the bounded rule without publishing"}}}}}}
}

func waitImprovementCandidate(t *testing.T, ctx context.Context, client *protocol.Client, id domain.RunID) api.RunStatus {
	t.Helper()
	for {
		response, err := client.Control(ctx, "status", api.ControlRequest{SchemaVersion: "v2", RunID: id})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var status api.RunStatus
		decodeResult(t, response, &status)
		if status.Run.Status == domain.RunWaiting && status.Run.WaitReason == "budget" {
			response, err = client.Control(ctx, "resume_budget", api.ControlRequest{SchemaVersion: "v2", RunID: id, Version: status.Run.Version})
			if err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
		} else if status.Run.Status == domain.RunWaiting && !slices.Contains([]string{"process_unknown", "cleanup_required", "evidence_unavailable"}, status.Run.WaitReason) {
			t.Fatal("unexpected improvement wait", status)
		}
		if status.Run.Status == domain.RunDone && status.Cleanup != nil && strings.HasSuffix(status.Cleanup.Blocker, ":awaiting_integration") {
			return status
		}
		if status.Run.Status == domain.RunFailed {
			t.Fatal("candidate failed", status)
		}
		select {
		case <-ctx.Done():
			t.Fatal("improvement stalled", status)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
