package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// R1: one owner-approved comparison creates bounded ordinary child Runs, not a
// second queue. Its identity, sanitized input and funding survive service restart.
func TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots(t *testing.T) {
	ctx := context.Background()
	state, original, parent := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	evolve := evolution.New(state, fs)
	feedback, err := original.ReportFeedback(ctx, "owner", "p", "replay-source", domain.FeedbackBody{RunID: parent.ID, Category: "process", Summary: "wrong answer", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	finding, err := evolve.PromoteFeedback(ctx, "owner", feedback.ID)
	if err != nil {
		t.Fatal(err)
	}
	fv := domain.FindingVersion{ID: finding.ID, Version: finding.Version}
	c, err := evolve.CreateCase(ctx, "owner", "p", domain.CaseCommand{CommandID: "case", Finding: fv, Name: "answer", Input: "sanitized question", RedactionNote: "synthetic", Expected: []domain.CaseExpectation{{ID: "answer", Verdict: domain.Pass, Description: "matches fixed answer"}}, Assertions: []domain.ReplayAssertion{{ID: "answer", Kind: "output-equals", Value: "expected answer"}}, Environment: "isolated-fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}})
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := evolve.Propose(ctx, "owner", "p", domain.ImprovementProposalCommand{CommandID: "proposal", Findings: []domain.FindingVersion{fv}, Kind: "control", Paths: []string{"harness"}, Hypothesis: "correct instructions", ExpectedBenefit: "correct answer", MaxCalls: 2, Reason: "bounded reproduction"})
	if err != nil {
		t.Fatal(err)
	}
	// Snapshot validity is supplied by the registered trust validator; the real
	// compiler is separately responsible for supported role/skill selection.
	settings, skills := evidence(t, fs, "settings"), evidence(t, fs, "skills")
	sources := []domain.TrustSourceRef{{Kind: "settings", Scope: "p", Generation: 1, Snapshot: settings}, {Kind: "skills", Scope: "p", Generation: 1, Snapshot: skills}}
	conditions := domain.ReplayConditions{Model: "fixture", Effort: "low", SessionPolicy: "fresh", Adapter: "fixture", AdapterVersion: "1", Workflow: "inquiry", WorkflowVersion: "v2.4", PolicyVersion: settings.ID, SkillVersion: skills.ID, TemplateVersion: "context-v5", Environment: "isolated-fixture"}
	plan, err := evolve.CreateReplayPlan(ctx, "owner", "p", domain.ReplayPlanCommand{CommandID: "plan", ProposalID: proposal.ID, Cases: []domain.ReplayCaseSelection{{CaseID: c.ID, Reason: "failure", Iterations: 1, MinimumMatches: 1}}, Baseline: conditions, Candidate: conditions, MaxCalls: 2, MaxElapsedMillis: 10000, Reason: "compare one case"})
	if err != nil {
		t.Fatal(err)
	}
	command := domain.ReplayStartCommand{CommandID: "start", PlanID: plan.ID, Parent: domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "original goal"}, Grade: "lean", BaselineSources: sources, CandidateSources: sources, Reason: "approve exact comparison"}
	options := []kernel.Option{kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithTrustValidator(replayTrustFixture{}), kernel.WithReplayEnvironments([]domain.ReplayEnvironment{{ID: "isolated-fixture", ProjectID: "p", Adapter: "fixture", AdapterVersion: "1", ExternalMode: "none"}})}
	svc := testService(state, options...)
	if _, err := svc.StartReplay(ctx, "other", command); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign replay authorized", err)
	}
	if _, err := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"})).StartReplay(ctx, "owner", command); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("unregistered external environment accepted", err)
	}
	execution, err := svc.StartReplay(ctx, "owner", command)
	if err != nil || len(execution.Slots) != 2 {
		t.Fatal(execution, err)
	}
	again, err := testService(state, options...).StartReplay(ctx, "owner", command)
	if err != nil || !reflect.DeepEqual(again, execution) {
		t.Fatal("start replay duplicated work", again, err)
	}
	command.Reason = "changed approval"
	if _, err := svc.StartReplay(ctx, "owner", command); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("same command changed", err)
	}
	for _, slot := range execution.Slots {
		child, err := state.ReadRun(ctx, slot.RunID)
		if err != nil {
			t.Fatal(err)
		}
		if child.ParentRunID != parent.ID || child.Request.Goal != domain.GoalAnswer || child.Request.Replay == nil || !reflect.DeepEqual(child.TrustSources, sources) {
			t.Fatal("lost common intake binding", child)
		}
		if _, err := svc.Submit(ctx, child.Request); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("public intake accepted internal replay binding", err)
		}
		oversized := domain.Plan{Workflow: "inquiry", Version: "v2.4", ContractHash: "fixture", InputRef: "fixture-input", BudgetCalls: child.Request.Replay.Calls + 1, Steps: []domain.StepSpec{{Name: "answer", Kind: domain.StepWork, Role: "reader", TimeoutMillis: 1000, Requirements: []string{"answer"}}}}
		if _, err := svc.SetPlan(ctx, child.ID, "owner", child.Version, oversized); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal("replay call allocation expanded", err)
		}
		if child.Request.Text != "sanitized question" {
			t.Fatal("artifact ID substituted for input", child.Request.Text)
		}
		if attempts, err := state.Attempts(ctx, child.ID); err != nil || len(attempts) != 0 {
			t.Fatal("intake executed work", attempts, err)
		}
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		children, err := tx.BudgetChildren(ctx, parent.ID)
		if err == nil && len(children) != 2 {
			t.Fatal("unexpected children", children)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

type replayTrustFixture struct{}

func (replayTrustFixture) Validate(context.Context, string, string, domain.ArtifactRef) error {
	return nil
}
