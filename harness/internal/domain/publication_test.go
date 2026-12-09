package domain

import (
	"strings"
	"testing"
)

// R2 adoption is tied to the exact approved improvement, not a convenient PASS
// from another proposal, source version or incomplete comparison.
func TestPublicationRequiresExactReviewedImprovementAndComparableReplay(t *testing.T) {
	snapshot := ArtifactRef{ID: "sha256:" + strings.Repeat("a", 64), Hash: strings.Repeat("a", 64), Size: 10}
	proposal := ImprovementProposal{ID: "proposal", ProjectID: "original", Actor: "owner", Status: "proposed", Command: ImprovementProposalCommand{CommandID: "p", Kind: "skill", Findings: []FindingVersion{{ID: "f", Version: 2}}, Paths: []string{"skills/example"}, Hypothesis: "fix instructions", ExpectedBenefit: "correct output", MaxCalls: 4, Reason: "confirmed defect"}}
	request := IntakeRequest{Actor: "owner", ProjectID: "central", RepoID: "repo", Source: "cli", ExternalKey: "improve", Text: "fix skill", Goal: GoalValidated, Improvement: &ImprovementRequest{ProposalID: proposal.ID, Reason: "human approval"}, BudgetParent: &BudgetParent{RunID: "original", ExpectedVersion: 1, Reason: "original goal"}, Routing: &RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"skills/example/SKILL.md"}}}}
	run := Run{ID: "improvement", Request: request, ParentRunID: "original", Improvement: &ImprovementAuthorization{Proposal: proposal}, Status: RunDone, Version: 5}
	plan := ReplayPlan{ID: "plan", Command: ReplayPlanCommand{ProposalID: proposal.ID}, Spec: ReplaySpec{Candidate: ReplayConditions{SkillVersion: snapshot.ID}}}
	result := ReplayResult{ExecutionID: "replay", Comparison: ReplayComparison{Quality: Pass, BudgetStatus: "within"}}
	candidate := Candidate{Target: Target{Kind: TargetCommit, Commit: &CommitTarget{RepoID: "repo", OID: strings.Repeat("b", 40)}}}
	command := PublicationCommand{CommandID: "publish", ImprovementRunID: run.ID, ExpectedRunVersion: 5, ReplayExecutionID: "replay", CommitOID: candidate.Target.Commit.OID, Version: "skill-2", Kind: "skills", Scope: "original", Snapshot: snapshot, SourcePath: "skills", ApprovalRef: "human-reviewed-pr-7", Reason: "adopt measured correction"}
	if err := ValidatePublicationBasis(command, run, plan, result, candidate); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unreviewed", "stale_run", "wrong_commit", "wrong_proposal", "other_replay", "quality_failure", "unknown_budget", "other_skill"} {
		t.Run(name, func(t *testing.T) {
			c, r, p, out := command, run, plan, result
			switch name {
			case "unreviewed":
				c.ApprovalRef = ""
			case "stale_run":
				r.Version++
			case "wrong_commit":
				c.CommitOID = strings.Repeat("c", 40)
			case "wrong_proposal":
				p.Command.ProposalID = "other"
			case "other_replay":
				out.ExecutionID = "other"
			case "quality_failure":
				out.Comparison.Quality = Fail
			case "unknown_budget":
				out.Comparison.BudgetStatus = "unknown"
			case "other_skill":
				p.Spec.Candidate.SkillVersion = "different snapshot"
			}
			if err := ValidatePublicationBasis(c, r, p, out, candidate); err == nil {
				t.Fatal("unapproved adoption accepted", name)
			}
		})
	}
}
