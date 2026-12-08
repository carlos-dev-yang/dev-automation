package integration_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestImprovementIntakeBindsReviewedProposalScopeAndOriginalBudgetAtomically(t *testing.T) {
	ctx := context.Background()
	state, original, parent := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(state, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs))
	evolve := evolution.New(state, fs)
	feedback, err := original.ReportFeedback(ctx, "owner", "p", "improvement-source", domain.FeedbackBody{RunID: parent.ID, Category: "skill", Summary: "ambiguous instruction", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	finding, err := evolve.PromoteFeedback(ctx, "owner", feedback.ID)
	if err != nil {
		t.Fatal(err)
	}
	proof := evidence(t, fs, "reproduction and human review of missing instruction")
	review := domain.FindingReviewCommand{CommandID: "confirm", ExpectedVersion: finding.Version, Disposition: "confirmed", Cause: "skill", Hypotheses: []domain.CauseHypothesis{{Cause: "skill", Reason: "missing boundary"}}, Evidence: []domain.ArtifactRef{proof}, Severity: domain.Medium, AffectedScope: []string{"skills/example"}, Reason: "reviewed reproduction"}
	decision, err := evolve.ReviewFinding(ctx, "owner", finding.ID, review)
	if err != nil {
		t.Fatal(err)
	}
	parent, err = state.ReadRun(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := evolve.Propose(ctx, "owner", "p", domain.ImprovementProposalCommand{CommandID: "proposal", Findings: []domain.FindingVersion{{ID: finding.ID, Version: decision.Result.Version}}, Kind: "skill", Paths: []string{"skills/example"}, Hypothesis: "clarify the boundary", ExpectedBenefit: "avoid repeated ambiguity", MaxCalls: 5, Reason: "bounded amendment"})
	if err != nil {
		t.Fatal(err)
	}
	// The central skills repository may be a different project owned by the same operator.
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		p, err := tx.ReadProject(ctx, "p")
		if err != nil {
			return err
		}
		p.ID, p.RepoID = "central", "central-repo"
		p.RepoPath, p.CommonDir = "/fixture/central", "/fixture/central/.git"
		p.WorkspaceRoot = "/fixture/central-workspaces"
		return tx.InsertProject(ctx, p)
	}); err != nil {
		t.Fatal(err)
	}
	req := domain.IntakeRequest{Actor: "owner", ProjectID: "central", RepoID: "central-repo", Source: "cli", ExternalKey: "approved-improvement", Text: "clarify the skill", Payload: "original context", Goal: domain.GoalValidated,
		BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "charge original goal"},
		Improvement:  &domain.ImprovementRequest{ProposalID: proposal.ID, Reason: "approve candidate work only"},
		Routing:      &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"skills/example/SKILL.md"}, RiskFlags: []string{}}}}
	for _, scenario := range []string{"non_operator", "scope_escape", "no_parent", "wrong_parent", "non_normative"} {
		t.Run(scenario, func(t *testing.T) {
			bad := req
			routing := *req.Routing
			bad.Routing = &routing
			service := svc
			switch scenario {
			case "non_operator":
				service = original
			case "scope_escape":
				routing.Assessment.Paths = []string{"skills/example-other/SKILL.md"}
			case "no_parent":
				bad.BudgetParent = nil
			case "wrong_parent":
				parentRef := *req.BudgetParent
				parentRef.RunID = "unrelated"
				bad.BudgetParent = &parentRef
			case "non_normative":
				routing.Assessment.Intent = "document"
				routing.Assessment.NonNormativeConfirmed = true
			}
			if _, err := service.Submit(ctx, bad); err == nil {
				t.Fatal("unapproved improvement accepted")
			}
		})
	}
	broken := testService(rejectImprovementReceipt{state}, kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs))
	if _, err := broken.Submit(ctx, req); err == nil {
		t.Fatal("receipt failure acknowledged")
	}
	unchanged, _ := state.ReadRun(ctx, parent.ID)
	if unchanged.Version != parent.Version {
		t.Fatal("parent approval partially consumed", unchanged)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { _, err := tx.FindIntake(ctx, req.Scope(), req.ExternalKey); return err }); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("intake survived rollback", err)
	}
	common := api.NewManaged(svc, nil)
	body := api.UserGoal{Improvement: req.Improvement, BudgetParent: req.BudgetParent, Routing: req.Routing, Source: req.Source, ExternalKey: req.ExternalKey, RepoID: req.RepoID, Text: req.Text, Goal: req.Goal, Payload: req.Payload}
	raw, err := domain.EncodeStrict(body)
	if err != nil {
		t.Fatal(err)
	}
	response, err := common.Invoke(ctx, "submit", api.Request{SchemaVersion: "v2", ProjectID: "central", CommandID: req.ExternalKey, Payload: raw}, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := state.ReadRun(ctx, response.(api.RunReceipt).RunID)
	if err != nil || child.Improvement == nil || !reflect.DeepEqual(child.Improvement.Proposal, proposal) || child.ParentRunID != parent.ID {
		t.Fatal(child, err)
	}
	restored, err := state.ReadRun(ctx, child.ID)
	if err != nil || !reflect.DeepEqual(restored, child) {
		t.Fatal("approval lost on read", restored, err)
	}
	plan := domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "sha256:contract", InputRef: "snapshot:approved", BudgetCalls: 6, GateReserve: 2, Steps: []domain.StepSpec{{Name: "candidate", Kind: domain.StepWork, Role: "worker", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}}}
	if _, err := svc.SetPlan(ctx, child.ID, "owner", child.Version, plan); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("proposal cost ceiling bypassed", err)
	}
	plan.BudgetCalls = 4
	active, err := svc.SetPlan(ctx, child.ID, "owner", child.Version, plan)
	if err != nil {
		t.Fatal(err)
	}
	grant := domain.BudgetGrantCommand{CommandID: "over-proposal", ExpectedVersion: active.Version, AdditionalCalls: 2, Reason: "try to exceed the approved proposal"}
	if _, err := svc.GrantRunBudget(ctx, child.ID, "owner", grant); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("grant bypassed proposal bound", err)
	}
	grant.CommandID, grant.AdditionalCalls = "within-proposal", 1
	if _, err := svc.GrantRunBudget(ctx, child.ID, "owner", grant); err != nil {
		t.Fatal(err)
	}
	_, err = svc.RequestLocalIntegration(ctx, child.ID, "owner", domain.LocalIntegrationCommand{CommandID: "publish-through-ff", ExpectedRunVersion: active.Version, StableRef: "refs/heads/stable", ExpectedStableOID: strings.Repeat("a", 40), CandidateOID: strings.Repeat("b", 40), Reason: "try regular integration instead of publication"})
	if !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("improvement exposed ordinary local integration", err)
	}
	// A later cause correction cannot rewrite an old intake receipt or approve a new one.
	review.CommandID, review.ExpectedVersion, review.Disposition, review.Cause = "reconsider", decision.Result.Version, "hypothesis", ""
	if _, err := evolve.ReviewFinding(ctx, "owner", finding.ID, review); err != nil {
		t.Fatal(err)
	}
	if replay, err := svc.Submit(ctx, req); err != nil || replay.ID != child.ID {
		t.Fatal("original receipt lost", replay, err)
	}
	current, _ := state.ReadRun(ctx, parent.ID)
	req.ExternalKey, req.BudgetParent.ExpectedVersion = "new-approval", current.Version
	if _, err := svc.Submit(ctx, req); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale proposal approved", err)
	}
	attempts, _ := state.Attempts(ctx, child.ID)
	if len(attempts) != 0 {
		t.Fatal("intake allocated execution", attempts)
	}
	// A further defect in a child still charges the original root. It must not
	// create a new budget tree or become impossible merely because it is follow-up work.
	nestedFeedback, err := svc.ReportFeedback(ctx, "owner", "central", "child-defect", domain.FeedbackBody{RunID: child.ID, Category: "skill", Summary: "another confirmed ambiguity", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	nestedFinding, err := evolve.PromoteFeedback(ctx, "owner", nestedFeedback.ID)
	if err != nil {
		t.Fatal(err)
	}
	nestedReview := domain.FindingReviewCommand{CommandID: "child-review", ExpectedVersion: nestedFinding.Version, Disposition: "confirmed", Cause: "skill", Hypotheses: []domain.CauseHypothesis{{Cause: "skill", Reason: "child reproduction"}}, Evidence: []domain.ArtifactRef{proof}, Severity: domain.Medium, AffectedScope: []string{"skills/example"}, Reason: "follow-up still belongs to original objective"}
	nestedDecision, err := evolve.ReviewFinding(ctx, "owner", nestedFinding.ID, nestedReview)
	if err != nil {
		t.Fatal(err)
	}
	nestedCommand := proposal.Command
	nestedCommand.CommandID, nestedCommand.Findings = "follow-up-proposal", []domain.FindingVersion{{ID: nestedFinding.ID, Version: nestedDecision.Result.Version}}
	nestedProposal, err := evolve.Propose(ctx, "owner", "central", nestedCommand)
	if err != nil {
		t.Fatal(err)
	}
	followup := req
	followup.ExternalKey = "follow-up-child"
	followup.Improvement = &domain.ImprovementRequest{ProposalID: nestedProposal.ID, Reason: "bounded root-funded follow-up"}
	root, err := state.ReadRun(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	followup.BudgetParent = &domain.BudgetParent{RunID: root.ID, ExpectedVersion: root.Version, Reason: "same original budget"}
	second, err := svc.Submit(ctx, followup)
	if err != nil || second.ParentRunID != parent.ID {
		t.Fatal("follow-up escaped or could not use original root budget", second, err)
	}
	// Public intake exposes the intent, never an authoritative proposal snapshot.
	body = api.UserGoal{Improvement: req.Improvement, BudgetParent: req.BudgetParent, Routing: req.Routing, Source: req.Source, ExternalKey: req.ExternalKey, RepoID: req.RepoID, Text: req.Text, Goal: req.Goal}
	raw, err = domain.EncodeStrict(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := common.Invoke(ctx, "submit", api.Request{SchemaVersion: "v2", ProjectID: "central", CommandID: "worker", Payload: raw}, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
}

type rejectImprovementReceipt struct{ ports.StateStore }
type rejectImprovementReceiptTx struct{ ports.StateTx }

func (s rejectImprovementReceipt) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectImprovementReceiptTx{tx}) })
}
func (t rejectImprovementReceiptTx) AppendEvent(ctx context.Context, e domain.Event) error {
	if e.Kind == "improvement.approved" {
		return errors.New("approval receipt unavailable")
	}
	return t.StateTx.AppendEvent(ctx, e)
}
