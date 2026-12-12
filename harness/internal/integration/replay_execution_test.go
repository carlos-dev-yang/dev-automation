package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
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
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"core/SKILL.md": {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nAnswer the question.\n")}}))
	if err != nil {
		t.Fatal(err)
	}
	skills, err := catalog.SaveSnapshot(ctx, fs)
	if err != nil {
		t.Fatal(err)
	}
	role := domain.RolePolicy{Role: "reader", Mode: "inquiry", Adapter: "fixture", Model: "fixture", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"core"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}
	settingsBody := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "p", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{role}, Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", Requirements: []string{"answer"}, Checks: []domain.CheckSpec{}, RequiredRoles: []string{}}}}}}
	raw, err := domain.EncodeStrict(settingsBody)
	if err != nil {
		t.Fatal(err)
	}
	settings := evidence(t, fs, string(raw))
	compiler := planning.New(fs, []domain.ExecutorCapability{{Adapter: "fixture", Version: "1", Models: []string{"fixture"}, Efforts: []string{"low"}, ReportSchemas: []string{"worker-v2"}, FreshSession: true}})
	sources := []domain.TrustSourceRef{{Kind: "settings", Scope: "p", Generation: 1, Snapshot: settings}, {Kind: "skills", Scope: "p", Generation: 1, Snapshot: skills}}
	conditions := domain.ReplayConditions{Model: "fixture", Effort: "low", SessionPolicy: "fresh", Adapter: "fixture", AdapterVersion: "1", Workflow: "inquiry", WorkflowVersion: "v2.4", PolicyVersion: settings.ID, SkillVersion: skills.ID, TemplateVersion: "context-v6", Environment: "isolated-fixture"}
	plan, err := evolve.CreateReplayPlan(ctx, "owner", "p", domain.ReplayPlanCommand{CommandID: "plan", ProposalID: proposal.ID, Cases: []domain.ReplayCaseSelection{{CaseID: c.ID, Reason: "failure", Iterations: 1, MinimumMatches: 1}}, Baseline: conditions, Candidate: conditions, MaxCalls: 2, MaxElapsedMillis: 10000, Reason: "compare one case"})
	if err != nil {
		t.Fatal(err)
	}
	command := domain.ReplayStartCommand{CommandID: "start", PlanID: plan.ID, Parent: domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "original goal"}, Grade: "lean", BaselineSources: sources, CandidateSources: sources, Reason: "approve exact comparison"}
	options := []kernel.Option{kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithTrustValidator(trust.New(fs)), kernel.WithExecutionInputs(compiler), kernel.WithReplayEnvironments([]domain.ReplayEnvironment{{ID: "isolated-fixture", ProjectID: "p", Adapter: "fixture", AdapterVersion: "1", ExternalMode: "none"}})}
	svc := testService(state, options...)
	if _, err := svc.StartReplay(ctx, "other", command); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign replay authorized", err)
	}
	if _, err := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"})).StartReplay(ctx, "owner", command); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("unregistered external environment accepted", err)
	}
	wakeups := 0
	transport := api.NewManaged(svc, func() { wakeups++ }, api.WithAdministration(fs, "/fixture"))
	accepted, err := transport.Admin(ctx, "start-replay", api.AdminRequest{SchemaVersion: "v2", Evolution: &api.EvolutionRequest{ReplayStart: &command}}, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	execution, ok := accepted.(domain.ReplayExecution)
	if !ok || wakeups != 1 {
		t.Fatal("common admin dispatch/wake missing", accepted, wakeups)
	}
	if len(execution.Slots) != 2 {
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
	// Extend the same journey: real compiler/SQLite/evidence, simulated executor
	// observations, and fixed independent output comparison. No worker PASS input.
	parent, err = state.ReadRun(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GrantRunBudget(ctx, parent.ID, "owner", domain.BudgetGrantCommand{CommandID: "replay-capacity", ExpectedVersion: parent.Version, AdditionalCalls: 4, Reason: "fund two replay slots"}); err != nil {
		t.Fatal(err)
	}
	executeReplaySlots(t, state, fs, svc, compiler, execution, "expected answer")
	collected, err := transport.Admin(ctx, "collect-replay", api.AdminRequest{SchemaVersion: "v2", Evolution: &api.EvolutionRequest{ID: execution.ID}}, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	result, ok := collected.(domain.ReplayResult)
	if !ok {
		t.Fatal("wrong comparison envelope", collected)
	}
	if result.Comparison.Quality != domain.Pass || result.Comparison.Calls != 2 || result.Comparison.BudgetStatus != "within" {
		t.Fatal("actual replay was not compared", result, err)
	}
	repeated, err := testService(state, options...).CollectReplay(ctx, "owner", execution.ID)
	if err != nil || !reflect.DeepEqual(repeated, result) {
		t.Fatal("comparison not idempotent", repeated, err)
	}

}

// Exercise real input, receipt, candidate, collection and inquiry acceptance.
// Only executor observations are simulated; no ReplayResult is inserted.
func executeReplaySlots(t *testing.T, state ports.StateStore, fs *evidencefs.Store, svc *kernel.Service, compiler *planning.Compiler, execution domain.ReplayExecution, answer string) {
	t.Helper()
	ctx := context.Background()
	for _, slot := range execution.Slots {
		child, err := state.ReadRun(ctx, slot.RunID)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := compiler.Compile(ctx, child, child.Request.Routing.Assessment, "lean", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetPlan(ctx, child.ID, "owner", child.Version, plan); err != nil {
			t.Fatal(err)
		}
		var steps []domain.Step
		if err := state.Transact(ctx, func(tx ports.StateTx) error { var err error; steps, err = tx.ReadSteps(ctx, child.ID, 1); return err }); err != nil {
			t.Fatal(err)
		}
		claim, err := svc.Claim(ctx, steps[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		effects, err := state.PendingEffects(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		var start domain.Effect
		for _, e := range effects {
			if e.AttemptID == claim.Attempt.ID && e.Kind == "start_attempt" {
				start = e
			}
		}
		claim, err = svc.BeginStart(ctx, start.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordStart(ctx, start.ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fixture", StartIdentity: string(claim.Attempt.ID)}}); err != nil {
			t.Fatal(err)
		}
		report := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "answer", ProgressRef: "answer", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "markdown", Content: answer}}
		raw, err := domain.EncodeStrict(report)
		if err != nil {
			t.Fatal(err)
		}
		output := evidence(t, fs, string(raw))
		body := evidence(t, fs, report.Artifact.Content)
		target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}
		rawOutput := output
		if slot.Arm == "baseline" {
			if err := svc.RegisterEvidence(ctx, output); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.SubmitAttempt(ctx, domain.SubmitCommand{CommandID: "managed-report", AttemptID: claim.Attempt.ID, Token: claim.Token, PlanRevision: claim.Attempt.PlanRevision, Generation: claim.Attempt.Generation, Submission: domain.Submission{Kind: "completed", ReportRef: output.ID, Target: target}}); err != nil {
				t.Fatal(err)
			}
			rawOutput = evidence(t, fs, `{"schema_version":"execution-error-v1","reason":"missing_report","report":null}`)
		}
		if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
			t.Fatal(err)
		}
		usage := domain.ExecutionUsage{ElapsedMillis: domain.KnownInt64{Known: true, Value: 10}, SourceKey: string(claim.Attempt.ID)}
		transcript := domain.ExecutionTranscript{SchemaVersion: "v2", OperationKey: "attempt:" + string(claim.Attempt.ID), Input: domain.ArtifactRef{}, Output: rawOutput, EffectiveModel: domain.KnownString{Known: true, Value: "fixture"}, EffectiveEffort: domain.KnownString{Known: true, Value: "low"}, Usage: usage, ExitKnown: true}
		if err := state.Transact(ctx, func(tx ports.StateTx) error {
			var err error
			transcript.Input, err = tx.ReadArtifact(ctx, claim.Attempt.InputRef)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		prepared, err := contextassembly.LoadStored(ctx, fs, transcript.Input)
		if err != nil {
			t.Fatal(err)
		}
		transcript.Requested = prepared.Manifest.Requested
		if slot.Arm == "candidate" {
			transcript.Stdout = []byte(`{"type":"rd.execution.observed","schema_version":"v1","model":"fixture","effort":"low"}` + "\n" + `{"type":"item.completed","item":{"text":"` + strings.Repeat("x", 800<<10) + `"}}`)
		}
		raw, err = json.Marshal(transcript)
		if err != nil {
			t.Fatal(err)
		}
		stage, err := fs.Stage(ctx, bytes.NewReader(raw), 4<<20)
		if err != nil {
			t.Fatal(err)
		}
		proof, err := fs.Finalize(ctx, stage)
		if err != nil {
			t.Fatal(err)
		}
		for _, ref := range []domain.ArtifactRef{output, rawOutput, proof} {
			if err := svc.RegisterEvidence(ctx, ref); err != nil {
				t.Fatal(err)
			}
		}
		if err := svc.RecordCollected(ctx, claim.Attempt.ID, domain.CollectedResult{CleanupComplete: true, OutputRef: output.ID, RawOutputRef: rawOutput.ID, TranscriptRef: proof.ID, Usage: usage, ExitCode: domain.KnownInt64{Known: true}}); err != nil {
			t.Fatal(err)
		}
		if err := svc.CaptureCandidate(ctx, claim.Attempt.ID, domain.CandidateObservation{OwnershipKnown: true, Target: target, Body: body, Manifest: evidence(t, fs, "candidate"), Report: output}); err != nil {
			t.Fatal(err)
		}
		if err := svc.AcceptInquiry(ctx, steps[0].ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.FinishRun(ctx, child.ID); err != nil {
			t.Fatal(err)
		}
	}
}
