package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestEvolutionHTTPRequiresOwnerReviewInsteadOfWorkerClaims(t *testing.T) {
	ctx := context.Background()
	state, base, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	feedback, err := base.ReportFeedback(ctx, "owner", "p", "report", domain.FeedbackBody{RunID: run.ID, Category: "skill", Summary: "check the rule", Details: "cause is only a claim", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner", "foreign"}))
	wakes := 0
	common := api.NewManaged(svc, func() { wakes++ }, api.WithAdministration(fs, t.TempDir()))
	req := api.AdminRequest{SchemaVersion: "v2", Evolution: &api.EvolutionRequest{ID: feedback.ID}}
	for _, p := range []api.Principal{{Actor: "owner", AttemptToken: "worker"}, {Actor: "foreign"}} {
		if _, err := common.Admin(ctx, "triage-feedback", req, p); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("worker or foreign owner triaged", err)
		}
	}
	token := strings.Repeat("t", 32)
	auth, err := protocol.OperatorAuth("owner", token)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	call := func(action string, request api.AdminRequest, dst any) {
		t.Helper()
		r, err := client.Admin(ctx, action, request)
		if err != nil || r.Error != nil {
			t.Fatal(action, r, err)
		}
		raw, err := json.Marshal(r.Result)
		if err != nil {
			t.Fatal(err)
		}
		if err := domain.DecodeStrict(raw, dst); err != nil {
			t.Fatal(err)
		}
	}
	var finding domain.EvolutionFinding
	call("triage-feedback", req, &finding)
	proof := evidence(t, fs, "Independent reproduction confirms a missing rule; proposed fix not yet approved.")
	review := domain.FindingReviewCommand{CommandID: "confirmed", ExpectedVersion: finding.Version, Disposition: "confirmed", Cause: "skill", Hypotheses: []domain.CauseHypothesis{{Cause: "skill", Reason: "reproduced rule omission"}}, Evidence: []domain.ArtifactRef{proof}, Severity: domain.Low, AffectedScope: []string{"skills"}, Reason: "owner assessed the independent reproduction"}
	req.Evolution = &api.EvolutionRequest{ID: finding.ID, Review: &review}
	var decision domain.FindingReview
	call("review-finding", req, &decision)
	if _, err := common.Admin(ctx, "read-finding", req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("read silently accepted review", err)
	}
	proposal := domain.ImprovementProposalCommand{CommandID: "draft-fix", Findings: []domain.FindingVersion{{ID: finding.ID, Version: decision.Result.Version}}, Kind: "skill", Paths: []string{"skills/example"}, Hypothesis: "clarify the missing rule", ExpectedBenefit: "avoid repeat ambiguity", MaxCalls: 2, Reason: "prepare reviewable change"}
	req.Evolution = &api.EvolutionRequest{ProjectID: "p", Proposal: &proposal}
	var proposed domain.ImprovementProposal
	call("propose-improvement", req, &proposed)
	req.Evolution = &api.EvolutionRequest{ID: proposed.ID}
	var read domain.ImprovementProposal
	call("read-proposal", req, &read)
	req.Evolution = &api.EvolutionRequest{ID: finding.ID}
	var reviewed domain.EvolutionFinding
	call("read-finding", req, &reviewed)
	var history domain.FindingHistory
	call("finding-history", req, &history)
	if len(history.Reviews) != 1 || history.Reviews[0].Actor != "owner" {
		t.Fatal(history)
	}
	if proposed.Status != "proposed" || read.ID != proposed.ID || reviewed.ConfirmedCause != "skill" || wakes != 0 {
		t.Fatal("triage launched or approved work", proposed, reviewed, wakes)
	}
	caseCommand := domain.CaseCommand{CommandID: "case", Finding: domain.FindingVersion{ID: finding.ID, Version: reviewed.Version}, Name: "independent reproduction", Input: "sanitized scenario", RedactionNote: "no original secrets copied", Expected: []domain.CaseExpectation{{ID: "rule", Verdict: domain.Pass, Description: "obey the clarified rule"}}, Environment: "temporary fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}}
	req.Evolution = &api.EvolutionRequest{ProjectID: "p", Case: &caseCommand}
	var created domain.EvolutionCase
	call("create-case", req, &created)
	req.Evolution = &api.EvolutionRequest{ID: created.ID}
	var savedCase domain.EvolutionCase
	call("read-case", req, &savedCase)
	response, err := client.Admin(ctx, "prepare-replay", req)
	if err != nil || response.Error == nil || response.Error.Code != "unsupported" {
		t.Fatal("unconfigured replay admitted", response, err)
	}
	req.Evolution = &api.EvolutionRequest{ID: proposed.ID}
	var cases domain.CasePage
	call("related-cases", req, &cases)
	if len(cases.Cases) != 1 || cases.Cases[0].ID != savedCase.ID {
		t.Fatal(cases, savedCase)
	}
	conditions := domain.ReplayConditions{Model: "fixture", Effort: "low", SessionPolicy: "fresh", Adapter: "local", AdapterVersion: "1", Workflow: "inquiry", WorkflowVersion: "1", PolicyVersion: "policy", SkillVersion: "before", TemplateVersion: "template", Environment: "temporary fixture"}
	comparison := domain.ReplayPlanCommand{CommandID: "compare", ProposalID: proposed.ID, Reason: "verify the affected case", Baseline: conditions, Candidate: conditions, MaxCalls: 2, MaxElapsedMillis: 10000, Cases: []domain.ReplayCaseSelection{{CaseID: created.ID, Reason: "source failure", Iterations: 1, MinimumMatches: 1}}}
	comparison.Candidate.SkillVersion = "after"
	req.Evolution = &api.EvolutionRequest{ProjectID: "p", ReplayPlan: &comparison}
	for _, p := range []api.Principal{{Actor: "owner", AttemptToken: "worker"}, {Actor: "foreign"}} {
		if _, err := common.Admin(ctx, "create-replay-plan", req, p); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal(err)
		}
	}
	var plan domain.ReplayPlan
	call("create-replay-plan", req, &plan)
	req.Evolution = &api.EvolutionRequest{ID: plan.ID, ReplayPlan: &comparison}
	for _, action := range []string{"read-replay-plan", "read-case", "read-finding"} {
		if _, err := common.Admin(ctx, action, req, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal("read accepted comparison command", action, err)
		}
	}
	req.Evolution = &api.EvolutionRequest{ID: plan.ID}
	var savedPlan domain.ReplayPlan
	call("read-replay-plan", req, &savedPlan)
	if savedPlan.ID != plan.ID || savedPlan.Spec.Cases[0].Expected[0].Verdict != domain.Pass || wakes != 0 {
		t.Fatal(savedPlan, wakes)
	}
	current, _ := state.ReadRun(ctx, run.ID)
	if current.Version != run.Version+1 || current.Status != run.Status || current.PlanRevision != run.PlanRevision {
		t.Fatal("skill confirmation must invalidate stale approvals without changing execution outcome", current)
	}
}
