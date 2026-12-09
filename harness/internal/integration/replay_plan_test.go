package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestEvolutionReplayPlanFreezesSelectedCaseExpectationsWithoutExecution(t *testing.T) {
	ctx := context.Background()
	state, kernel, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := evolution.New(state, fs)
	feedback, err := kernel.ReportFeedback(ctx, "owner", "p", "replay-feedback", domain.FeedbackBody{RunID: run.ID, Category: "process", Summary: "repeated work", Details: "synthetic reproduction", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	finding, err := svc.PromoteFeedback(ctx, "owner", feedback.ID)
	if err != nil {
		t.Fatal(err)
	}
	fv := domain.FindingVersion{ID: finding.ID, Version: finding.Version}
	c, err := svc.CreateCase(ctx, "owner", "p", domain.CaseCommand{CommandID: "case", Finding: fv, Name: "bounded retry", Input: "synthetic request", RedactionNote: "synthetic", Expected: []domain.CaseExpectation{{ID: "retry", Verdict: domain.Fail, Description: "refuse an unbounded retry"}}, Environment: "fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.Propose(ctx, "owner", "p", domain.ImprovementProposalCommand{CommandID: "proposal", Findings: []domain.FindingVersion{fv}, Kind: "control", Paths: []string{"harness"}, Hypothesis: "bounded retries reduce waste", ExpectedBenefit: "fewer attempts", MaxCalls: 8, Reason: "reproduce before changing"})
	if err != nil {
		t.Fatal(err)
	}
	conditions := domain.ReplayConditions{Model: "model-v1", Effort: "low", SessionPolicy: "fresh", Adapter: "local", AdapterVersion: "1", Workflow: "inquiry", WorkflowVersion: "1", PolicyVersion: "policy-v1", SkillVersion: "skill-v1", TemplateVersion: "template-v1", Environment: "fixture"}
	cmd := domain.ReplayPlanCommand{CommandID: "comparison", ProposalID: p.ID, Reason: "related case only", Baseline: conditions, Candidate: conditions, MaxCalls: 4, MaxElapsedMillis: 60000, Cases: []domain.ReplayCaseSelection{{CaseID: c.ID, Reason: "reported failure", Iterations: 2, MinimumMatches: 2, MaxRegressions: 0}}}
	cmd.Candidate.PolicyVersion = "policy-v2"
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal("read budget before planning", err)
	}
	if _, err := svc.CreateReplayPlan(ctx, "foreign", "p", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := evolution.New(&rejectReplayPlanCommit{StateStore: state}, fs).CreateReplayPlan(ctx, "owner", "p", cmd); err == nil {
		t.Fatal("failed transaction accepted")
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { _, err := tx.FindReplayPlan(ctx, "p", cmd.CommandID); return err }); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("receipt survived rollback", err)
	}
	plan, err := svc.CreateReplayPlan(ctx, "owner", "p", cmd)
	if err != nil || plan.Status != "planned" || len(plan.Spec.Cases) != 1 || plan.Spec.Cases[0].CaseHash != c.CommandHash || !reflect.DeepEqual(plan.Spec.Cases[0].Expected, c.Expected) {
		t.Fatal(plan, err)
	}
	if again, err := svc.CreateReplayPlan(ctx, "owner", "p", cmd); err != nil || !reflect.DeepEqual(again, plan) {
		t.Fatal(again, err)
	}
	changed := cmd
	changed.MaxCalls++
	if _, err := svc.CreateReplayPlan(ctx, "owner", "p", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("frozen conditions changed", err)
	}
	changed.CommandID = "over-proposal-limit"
	changed.MaxCalls = 9
	if _, err := svc.CreateReplayPlan(ctx, "owner", "p", changed); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("proposal bound bypassed", err)
	}
	if _, err := svc.ReadReplayPlan(ctx, "foreign", plan.ID); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if stored, err := evolution.New(state, fs).ReadReplayPlan(ctx, "owner", plan.ID); err != nil || !reflect.DeepEqual(stored, plan) {
		t.Fatal(stored, err)
	}
	otherFeedback, err := kernel.ReportFeedback(ctx, "owner", "p", "regression-feedback", domain.FeedbackBody{Category: "process", Summary: "existing regression", Details: "separate observed behavior", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	otherFinding, err := svc.PromoteFeedback(ctx, "owner", otherFeedback.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherCase, err := svc.CreateCase(ctx, "owner", "p", domain.CaseCommand{CommandID: "regression-case", Finding: domain.FindingVersion{ID: otherFinding.ID, Version: otherFinding.Version}, Name: "old regression", Input: "synthetic regression", RedactionNote: "synthetic", Expected: c.Expected, Environment: "fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}})
	if err != nil {
		t.Fatal(err)
	}
	extra := domain.ReplayCaseSelection{CaseID: otherCase.ID, Reason: "affected existing behavior", Iterations: 2, MinimumMatches: 2}
	withRegression := cmd
	withRegression.CommandID, withRegression.MaxCalls = "with-regression", 8
	withRegression.Cases = []domain.ReplayCaseSelection{extra}
	if _, err := svc.CreateReplayPlan(ctx, "owner", "p", withRegression); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("only unrelated cases accepted", err)
	}
	withRegression.Cases = append(withRegression.Cases, cmd.Cases[0])
	regressionPlan, err := svc.CreateReplayPlan(ctx, "owner", "p", withRegression)
	if err != nil || len(regressionPlan.Spec.Cases) != 2 {
		t.Fatal("explicit impact regression excluded", regressionPlan, err)
	}
	// Refusing the actual input prevents creation; an old receipt remains history.
	missing := cmd
	missing.CommandID = "lost-input"
	unavailable := evolution.New(state, missingReplayEvidence{fs})
	if _, err := unavailable.CreateReplayPlan(ctx, "owner", "p", missing); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("missing input accepted", err)
	}
	if prior, err := unavailable.CreateReplayPlan(ctx, "owner", "p", cmd); err != nil || prior.ID != plan.ID {
		t.Fatal("historical receipt lost", prior, err)
	}
	// Later cause revision neither changes a frozen plan nor authorizes a new one.
	_, err = svc.ReviewFinding(ctx, "owner", finding.ID, domain.FindingReviewCommand{CommandID: "revise", ExpectedVersion: 1, Disposition: "hypothesis", Hypotheses: []domain.CauseHypothesis{{Cause: "model", Reason: "instruction ignored"}}, Evidence: []domain.ArtifactRef{}, Severity: domain.Medium, AffectedScope: []string{"execution"}, Reason: "reconsider cause"})
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := svc.CreateReplayPlan(ctx, "owner", "p", cmd); err != nil || replay.ID != plan.ID {
		t.Fatal(replay, err)
	}
	cmd.CommandID = "stale-proposal"
	if _, err := svc.CreateReplayPlan(ctx, "owner", "p", cmd); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale proposal accepted", err)
	}
	after, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal("read budget after planning", err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil {
		t.Fatal("read attempts after planning", err)
	}
	if after != before || len(attempts) != 0 {
		t.Fatal("planning silently launched work", before, after, attempts)
	}
}

type rejectReplayPlanCommit struct{ ports.StateStore }

type missingReplayEvidence struct{ ports.EvidenceStore }

func (missingReplayEvidence) Verify(context.Context, domain.ArtifactRef) error {
	return domain.ErrEvidenceUnavailable
}

type rejectReplayPlanTx struct{ ports.StateTx }

func (s *rejectReplayPlanCommit) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectReplayPlanTx{tx}) })
}
func (t rejectReplayPlanTx) InsertReplayPlan(ctx context.Context, p domain.ReplayPlan) error {
	if err := t.StateTx.InsertReplayPlan(ctx, p); err != nil {
		return err
	}
	return errors.New("replay plan receipt commit failed")
}
