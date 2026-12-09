package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
	"reflect"
	"testing"
	"testing/fstest"
)

type publicationFiles struct{ files []domain.PublicationFile }

func (p *publicationFiles) ReadPublicationFiles(context.Context, domain.Project, string, string) ([]domain.PublicationFile, error) {
	return p.files, nil
}

// R2: candidate work, independent validation, stored comparison, exact source
// adoption and restart idempotency are one journey; activation is separate.
func TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources(t *testing.T) {
	ctx := context.Background()
	state, original, parent := plannedRunForRequest(t, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "original", ProjectID: "p", RepoID: "r", Text: "fix main.go", Goal: domain.GoalValidated, Routing: &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"main.go"}}}}, []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "w", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}}, func(_ domain.Run, p *domain.Plan) {
		p.ModelTimeBudgetMillis = 5000
		p.ModelTimeGateReserveMillis = 2000
	})
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	body := []byte("---\nname: example\ndescription: example\nmetadata:\n  status: official\n  version: '2.0'\n  scopes: [core]\n---\nFixed instruction.\n")
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"example/SKILL.md": {Data: body}}))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := catalog.SaveSnapshot(ctx, fs)
	if err != nil {
		t.Fatal(err)
	}
	source := &publicationFiles{[]domain.PublicationFile{{Path: "skills/example/SKILL.md", Data: body}}}
	options := []kernel.Option{kernel.WithOperators([]string{"owner"}), kernel.WithEvidence(fs), kernel.WithTrustValidator(trust.New(fs)), kernel.WithPublicationSources(source)}
	svc := testService(state, options...)
	evolve := evolution.New(state, fs)
	feedback, err := original.ReportFeedback(ctx, "owner", "p", "publication-source", domain.FeedbackBody{RunID: parent.ID, Category: "skill", Summary: "instruction defect", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := evolve.PromoteFeedback(ctx, "owner", feedback.ID)
	if err != nil {
		t.Fatal(err)
	}
	proof := evidence(t, fs, "human reviewed reproduction")
	review, err := evolve.ReviewFinding(ctx, "owner", f.ID, domain.FindingReviewCommand{CommandID: "confirm", ExpectedVersion: f.Version, Disposition: "confirmed", Cause: "skill", Hypotheses: []domain.CauseHypothesis{{Cause: "skill", Reason: "missing instruction"}}, Evidence: []domain.ArtifactRef{proof}, Severity: domain.Medium, AffectedScope: []string{"skills/example"}, Reason: "reproduction"})
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := evolve.Propose(ctx, "owner", "p", domain.ImprovementProposalCommand{CommandID: "proposal", Findings: []domain.FindingVersion{{ID: f.ID, Version: review.Result.Version}}, Kind: "skill", Paths: []string{"skills/example"}, Hypothesis: "clarify", ExpectedBenefit: "correct answer", MaxCalls: 5, Reason: "reviewed"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err = state.ReadRun(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "improve", ProjectID: "p", RepoID: "r", Text: "clarify", Goal: domain.GoalValidated, BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "original goal"}, Improvement: &domain.ImprovementRequest{ProposalID: proposal.ID, Reason: "approve candidate only"}, Routing: &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "code", RequirementsClear: true, SingleSlice: true, Paths: []string{"skills/example/SKILL.md"}}}})
	if err != nil {
		t.Fatal(err)
	}
	err = state.Transact(ctx, func(tx ports.StateTx) error {
		return tx.InsertWorkspace(ctx, domain.Workspace{ID: "improve", ProjectID: "p", RepoID: "r", CreatedForRunID: child.ID, Path: t.TempDir(), Mode: "run_worktree", Lifecycle: "active", Reservation: "free"})
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err = svc.SetPlan(ctx, child.ID, "owner", child.Version, domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "sha256:contract", InputRef: "snapshot:approved", BudgetCalls: 5, GateReserve: 2, Steps: []domain.StepSpec{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, WorkspaceID: "improve", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}}})
	if err != nil {
		t.Fatal(err)
	}
	child, oid := verifyCandidateJourney(t, state, fs, svc, child)
	child, err = svc.FinishRun(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	sample, err := evolve.CreateCase(ctx, "owner", "p", domain.CaseCommand{CommandID: "case", Finding: domain.FindingVersion{ID: f.ID, Version: review.Result.Version}, Name: "fixed output", Input: "question", RedactionNote: "synthetic", Expected: []domain.CaseExpectation{{ID: "answer", Verdict: domain.Pass, Description: "fixed answer"}}, Assertions: []domain.ReplayAssertion{{ID: "answer", Kind: "output-equals", Value: "answer"}}, Environment: "fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}})
	if err != nil {
		t.Fatal(err)
	}
	conditions := domain.ReplayConditions{Model: "fixture", Effort: "low", SessionPolicy: "fresh", Adapter: "fixture", AdapterVersion: "1", Workflow: "inquiry", WorkflowVersion: "v2.4", PolicyVersion: "policy", SkillVersion: snapshot.ID, TemplateVersion: "context-v5", Environment: "fixture"}
	plan, err := evolve.CreateReplayPlan(ctx, "owner", "p", domain.ReplayPlanCommand{CommandID: "plan", ProposalID: proposal.ID, Cases: []domain.ReplayCaseSelection{{CaseID: sample.ID, Reason: "failure", Iterations: 1, MinimumMatches: 1}}, Baseline: conditions, Candidate: conditions, MaxCalls: 2, MaxElapsedMillis: 1000, Reason: "compare"})
	if err != nil {
		t.Fatal(err)
	}
	// Seed the already-collected immutable replay boundary; R1 exercises real collection.
	result := domain.ReplayResult{ExecutionID: "replay", Observations: []domain.ReplayObservation{}}
	for _, arm := range []string{"baseline", "candidate"} {
		result.Observations = append(result.Observations, domain.ReplayObservation{CaseID: sample.ID, Arm: arm, Iteration: 1, ExecutionID: arm, Conditions: &conditions, Results: []domain.ReplayCriterion{{ID: "answer", Verdict: domain.Pass}}, Evidence: []domain.ArtifactRef{proof}, Calls: 1, Usage: domain.ExecutionUsage{SourceKey: arm, ElapsedMillis: domain.KnownInt64{Known: true, Value: 1}}})
	}
	result.Comparison = domain.CompareReplay(plan.Spec, result.Observations, map[domain.ArtifactRef]bool{proof: true})
	if result.Comparison.Quality != domain.Pass || result.Comparison.BudgetStatus != "within" {
		t.Fatal("invalid collected replay fixture", result.Comparison)
	}
	err = state.Transact(ctx, func(tx ports.StateTx) error {
		if err := tx.InsertReplayExecution(ctx, domain.ReplayExecution{ID: "replay", ProjectID: "p", Actor: "owner", Command: domain.ReplayStartCommand{CommandID: "start", PlanID: plan.ID, Parent: domain.BudgetParent{RunID: parent.ID}}}); err != nil {
			return err
		}
		return tx.InsertReplayResult(ctx, result)
	})
	if err != nil {
		t.Fatal(err)
	}
	command := domain.PublicationCommand{CommandID: "publish", ImprovementRunID: child.ID, ExpectedRunVersion: child.Version, ReplayExecutionID: "replay", CommitOID: oid, Version: "2.0", Kind: "skills", Scope: "p", Snapshot: snapshot, SourcePath: "skills", ApprovalRef: "human-reviewed-pr", Reason: "adopt fix"}
	source.files[0].Data = []byte("different committed bytes")
	if _, err := svc.PublishImprovement(ctx, "owner", command); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unrelated snapshot published", err)
	}
	source.files[0].Data = body
	pub, err := svc.PublishImprovement(ctx, "owner", command)
	if err != nil {
		t.Fatal(err)
	}
	again, err := testService(state, options...).PublishImprovement(ctx, "owner", command)
	if err != nil || !reflect.DeepEqual(pub, again) {
		t.Fatal("publication duplicated", again, err)
	}
	if _, err := state.ReadActivation(ctx, "skills", "p"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("publication activated sources", err)
	}
	finding, err := evolve.ReadFinding(ctx, "owner", f.ID)
	if err != nil || finding.Status != "confirmed" || finding.ConfirmedCause != "skill" {
		t.Fatal("publication cleared original hold", finding, err)
	}
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
	if _, err := driver.Advance(ctx, parent.ID, false); err != nil {
		t.Fatal(err)
	}
	// R3: adoption activates only the approved scope; original work resumes in a
	// fresh revision without rewriting cause history or resetting spent budgets.
	activation, err := svc.ActivatePublication(ctx, "owner", domain.PublicationActivationCommand{CommandID: "activate", PublicationID: pub.ID, ExpectedGeneration: 0, Reason: "adopt for project"})
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := svc.ActivatePublication(ctx, "owner", activation.Command)
	if err != nil || !reflect.DeepEqual(activation, repeated) {
		t.Fatal("activation replay", repeated, err)
	}
	parent, err = state.ReadRun(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := state.ReadBudget(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	var old domain.PlanRecord
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		old, err = tx.ReadPlan(ctx, parent.ID, parent.PlanRevision)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	role := domain.RolePolicy{Role: "worker", Mode: "work", Adapter: "fixture", Model: "fixture", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"example"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}
	roles := []domain.RolePolicy{role}
	for _, name := range []string{"a", "b"} {
		r := role
		r.Role = name
		r.Mode = "evaluate"
		r.ReportSchema = "evaluation-v2"
		roles = append(roles, r)
	}
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "p", Workflows: []domain.WorkflowSettings{{Name: "quick-code", Version: "v2.4", Grade: "lean", BudgetCalls: 5, GateReserve: 2, Roles: roles, Steps: []domain.WorkflowStep{{Name: "implement", Kind: domain.StepWork, Role: "worker", Mutable: true, RequiredRoles: []string{"a", "b"}, Requirements: []string{"fix"}, Checks: []domain.CheckSpec{{ID: "test", Version: "1", Command: "test", Required: true, TimeoutMillis: 1000, DefinitionHash: "approved"}}}}}}}
	rawSettings, err := domain.EncodeStrict(settings)
	if err != nil {
		t.Fatal(err)
	}
	settingsRef := evidence(t, fs, string(rawSettings))
	// The original synthetic fixture omitted approved sources; seed its existing
	// settings source before testing the real compiler boundary (no Run mutation API).
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		return tx.ReplaceRunSources(ctx, parent.ID, parent.Version, []domain.TrustSourceRef{{Kind: "settings", Scope: "p", Generation: 1, Snapshot: settingsRef}})
	}); err != nil {
		t.Fatal(err)
	}
	compiler := planning.New(fs, []domain.ExecutorCapability{{Adapter: "fixture", Version: "1", Models: []string{"fixture"}, Efforts: []string{"low"}, ReportSchemas: []string{"worker-v2", "evaluation-v2"}, FreshSession: true}})
	router, err := planning.NewRouter(compiler, "lean", planning.WithQuickWorkflows())
	if err != nil {
		t.Fatal(err)
	}
	resumeService := testService(state, append(options, kernel.WithRevisionPlanner(router), kernel.WithExecutionInputs(compiler))...)
	resume := domain.PublicationResumeCommand{CommandID: "resume", PublicationID: pub.ID, RunID: parent.ID, ExpectedRunVersion: parent.Version, ActivationGeneration: activation.Activation.Generation, Reason: "reviewed impact; retry with fixed skill"}
	receipt, err := resumeService.ResumePublication(ctx, "owner", resume)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := state.ReadRun(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := state.ReadBudget(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.ID != parent.ID || resumed.PlanRevision != parent.PlanRevision+1 || resumed.Status != domain.RunActive || !reflect.DeepEqual(before, after) || len(resumed.TrustSources) != 2 || resumed.TrustSources[1].Snapshot != snapshot {
		t.Fatal("resume lost identity/budget/source", resumed, before, after)
	}
	againResume, err := resumeService.ResumePublication(ctx, "owner", resume)
	if err != nil || !reflect.DeepEqual(receipt, againResume) {
		t.Fatal("resume not idempotent", err)
	}
	resolved, err := evolve.ReadFinding(ctx, "owner", f.ID)
	if err != nil || resolved.Status != "resolved" || resolved.ConfirmedCause != "skill" || resolved.LastReviewID != finding.LastReviewID {
		t.Fatal("cause history rewritten", resolved, err)
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		prior, err := tx.ReadPlan(ctx, parent.ID, parent.PlanRevision)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(prior, old) {
			return domain.ErrConflict
		}
		return nil
	}); err != nil {
		t.Fatal("previous plan lost", err)
	}

}
