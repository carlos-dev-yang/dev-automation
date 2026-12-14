//go:build darwin

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

func TestDaemonProviderProcess(t *testing.T) {
	if os.Getenv("HARNESS_PROVIDER_HELPER") == "" {
		return
	}
	value := func(key string) string {
		i := slices.Index(os.Args, key)
		if i < 0 || i+1 >= len(os.Args) {
			return ""
		}
		return os.Args[i+1]
	}
	prompt, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if err != nil || !bytes.Contains(prompt, []byte("original payload")) || value("-m") != "fixture" || os.Getenv("RD_ATTEMPT_TOKEN") == "" {
		os.Exit(41)
	}
	if os.Getenv("HARNESS_DEVELOPMENT_HELPER") != "" {
		runDevelopmentProvider(t, prompt, value)
		return
	}
	if !bytes.Contains(prompt, []byte(`"mode":"inquiry"`)) {
		runMutationProvider(t, prompt, value)
		return
	}
	if value("-s") != "read-only" {
		os.Exit(45)
	}
	source, err := os.ReadFile(filepath.Join(value("-C"), "source.txt"))
	if err != nil {
		os.Exit(42)
	}
	report := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "source answer", ProgressRef: "answer", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "text", Content: string(source)}}
	raw, err := json.Marshal(report)
	if err != nil {
		os.Exit(43)
	}
	if err := os.WriteFile(value("-o"), raw, 0600); err != nil {
		os.Exit(44)
	}
	fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":4}}`)
	os.Exit(0)
}
func TestDaemonAcceptsPlansExecutesAndCleansInquiryThroughHTTP(t *testing.T) {
	runAutomaticHTTP(t, "inquiry")
}
func TestDaemonVerifiesAndRetiresChangesThroughHTTP(t *testing.T) {
	for _, workflow := range []string{"quick-code", "quick-document"} {
		t.Run(workflow, func(t *testing.T) { runAutomaticHTTP(t, workflow) })
	}
}
func TestFeedbackOutcome(t *testing.T) {
	t.Setenv("HARNESS_DECISION_FIXTURE", "yes")
	runAutomaticHTTPMode(t, "inquiry", true)
}
func TestQuickRepair(t *testing.T) {
	t.Setenv("HARNESS_REPAIR_FIXTURE", "1")
	runAutomaticScenario(t, "quick-code", false, false, false, "", func(ctx context.Context, r *daemonRuntime, _ *protocol.Client, result kernel.ValidatedResult) {
		events, err := r.store.Events(ctx, result.RunID, 0)
		if err != nil {
			t.Fatal(err)
		}
		var verdicts []string
		for _, e := range events {
			if e.Kind == "verification.finished" {
				verdicts = append(verdicts, e.Payload)
			}
		}
		if !slices.Equal(verdicts, []string{"FAIL", "PASS"}) {
			t.Fatal(verdicts)
		}
	})
}
func TestRequiredMCPFileOnly(t *testing.T) {
	t.Setenv("HARNESS_FILE_ONLY", "1")
	runAutomaticHTTPMode(t, "inquiry", true)
}
func TestDaemonManagedMCPGuideSubmitAndCleanup(t *testing.T) {
	runAutomaticHTTPMode(t, "inquiry", true)
}

// TC-02 keeps MCP skill delivery, committed work and both evaluators in one Run.
func TestDaemonManagedMCPCodeJourney(t *testing.T) {
	runAutomaticScenario(t, "quick-code", true, false, false, "", func(ctx context.Context, runtime *daemonRuntime, client *protocol.Client, result kernel.ValidatedResult) {
		attempts, err := runtime.store.Attempts(ctx, result.RunID)
		if err != nil || len(attempts) != 3 {
			t.Fatal("worker plus independent A/B required", attempts, err)
		}
		for _, attempt := range attempts {
			if err := runtime.store.Transact(ctx, func(tx ports.StateTx) error {
				receipt, err := tx.SubmissionForAttempt(ctx, attempt.ID)
				if err != nil {
					return err
				}
				if receipt.ID != "mcp-worker-result" {
					return domain.ErrConflict
				}
				return nil
			}); err != nil {
				t.Fatal("MCP receipt missing", attempt.ID, err)
			}
		}
		response, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "calls", RunID: result.RunID}})
		if err != nil || response.Error != nil {
			t.Fatal(err, response.Error)
		}
		var ledger domain.Ledger
		decodeResult(t, response, &ledger)
		if len(ledger.Calls) != 3 || ledger.Input == nil || *ledger.Input != 36 {
			t.Fatal("incorrect settlement", ledger)
		}
		for _, call := range ledger.Calls {
			v := call.Timeline
			if v == nil || v.Observed == 0 || v.Aggregated == 0 || v.Submitted == 0 || v.Reserved == 0 || v.Repeated == 0 || v.Delivered <= v.Repeated || v.Status != "verified" {
				t.Fatal("incomplete observation", v)
			}
		}
		t.Logf("TC-02 run=%s candidate=%+v attempts=%d: MCP receipts, checks, independent A/B and preservation verified", result.RunID, result.Candidate.Target, len(attempts))
	})
}
func runAutomaticHTTP(t *testing.T, workflow string) {
	runAutomaticHTTPMode(t, workflow, false)
}
func runAutomaticHTTPMode(t *testing.T, workflow string, managedMCP bool, integrate ...bool) {
	t.Helper()
	runAutomaticScenario(t, workflow, managedMCP, len(integrate) > 0 && integrate[0], false, "")
}
func TestDaemonManagedAdvisoryCheckKeepsFormalValidationAndCleansCapture(t *testing.T) {
	runAutomaticScenario(t, "quick-document", false, false, true, "")
}
func runAutomaticScenario(t *testing.T, workflow string, managedMCP, integrate, advisory bool, remoteSync string, onResult ...func(context.Context, *daemonRuntime, *protocol.Client, kernel.ValidatedResult)) {
	t.Helper()
	runAutomaticScenarioWithSetup(t, workflow, managedMCP, integrate, advisory, remoteSync, nil, onResult...)
}
func runAutomaticScenarioWithSetup(t *testing.T, workflow string, managedMCP, integrate, advisory bool, remoteSync string, setup func(*RuntimeConfig, string), onResult ...func(context.Context, *daemonRuntime, *protocol.Client, kernel.ValidatedResult)) {
	t.Helper()
	runAutomaticLifecycle(t, false, workflow, managedMCP, integrate, advisory, remoteSync, setup, onResult...)
}

func TestDoneShutdownReopensWithoutRepeatingCandidate(t *testing.T) {
	runAutomaticLifecycle(t, true, "quick-code", true, false, false, "", func(c *RuntimeConfig, _ string) { c.ShutdownMillis = 10000 })
}

func runAutomaticLifecycle(t *testing.T, restartAtDone bool, workflow string, managedMCP, integrate, advisory bool, remoteSync string, setup func(*RuntimeConfig, string), onResult ...func(context.Context, *daemonRuntime, *protocol.Client, kernel.ValidatedResult)) {
	t.Helper()
	config := daemonFixture(t)
	config.DefaultGrade = "lean"
	config.Provider.ManagedMCP = managedMCP || advisory
	// This checks a full multi-process lifecycle, not throughput. Leave room for
	// concurrent package/race suites without changing individual Attempt limits.
	config.ShutdownMillis = 10000
	config.CheckCommands = map[string]CheckCommandConfig{"content": {Executable: "/usr/bin/grep"}}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var advisoryBinary string
	fileOnly := os.Getenv("HARNESS_FILE_ONLY") == "1"
	if managedMCP && !fileOnly || advisory {
		compiled := filepath.Join(t.TempDir(), "mcp-worker")
		build := exec.Command("go", "build", "-o", compiled, "../mcp/testdata/worker")
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatal(string(output), err)
		}
		if managedMCP || advisory {
			binary = compiled
		}
		if advisory {
			advisoryBinary = compiled
		}
	}
	t.Setenv("HARNESS_PROVIDER_HELPER", binary)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	config.Provider.EnvNames = []string{"HARNESS_PROVIDER_HELPER", "GORACE"}
	if os.Getenv("HARNESS_REPAIR_FIXTURE") != "" {
		config.Provider.EnvNames = append(config.Provider.EnvNames, "HARNESS_REPAIR_FIXTURE")
	}
	if managedMCP && workflow == "quick-code" || advisory {
		t.Setenv("HARNESS_USAGE_FIXTURE", "1")
		config.Provider.EnvNames = append(config.Provider.EnvNames, "HARNESS_USAGE_FIXTURE")
	}
	if workflow == "dev-feature" {
		t.Setenv("HARNESS_DEVELOPMENT_HELPER", "1")
		config.Provider.EnvNames = append(config.Provider.EnvNames, "HARNESS_DEVELOPMENT_HELPER")
		config.Provider.Efforts = append(config.Provider.Efforts, "high")
	}
	if advisory {
		t.Setenv("HARNESS_ADVISORY_HELPER", advisoryBinary)
		config.Provider.EnvNames = append(config.Provider.EnvNames, "HARNESS_ADVISORY_HELPER")
	}
	script, err := os.ReadFile(config.Provider.Executable)
	if err != nil {
		t.Fatal(err)
	}
	invocation := `exec "$HARNESS_PROVIDER_HELPER" -test.run=^TestDaemonProviderProcess$ -- "$@"`
	if managedMCP && !fileOnly || advisory {
		invocation = `exec "$HARNESS_PROVIDER_HELPER" "$@"`
	}
	script = bytes.Replace(script, []byte("exit 80"), []byte(invocation), 1)
	if err := os.WriteFile(config.Provider.Executable, script, 0700); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("fixed source answer"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-b", "stable"}, {"add", "source.txt"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "-c", "commit.gpgsign=false", "commit", "-m", "baseline"}} {
		command := exec.Command("/usr/bin/git", args...)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatal(string(output), err)
		}
	}
	if setup != nil {
		setup(&config, repo)
	}
	runtime, err := openRuntime(context.Background(), config, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	work, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() { done <- runtime.serve(work, func(address string) { ready <- address }) }()
	defer func() {
		if done == nil {
			return
		}
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	var address string
	select {
	case address = <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("not ready")
	}
	client, err := protocol.NewClient("http://"+address, os.Getenv(config.TokenEnv))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, stop := context.WithTimeout(context.Background(), 60*time.Second)
	defer stop()
	admin := func(action string, req api.AdminRequest) api.Response {
		t.Helper()
		response, err := client.Admin(ctx, action, req)
		if err != nil || response.Error != nil {
			t.Fatal(action, response, err)
		}
		return response
	}
	admin("register-project", api.AdminRequest{SchemaVersion: "v2", Project: &domain.ProjectRegistration{ID: "project", RepoID: "repo", RepoPath: repo, StableRef: "refs/heads/stable"}})
	files := []skillset.PackageFile{{Skill: "base", Path: "SKILL.md", Data: []byte("---\nname: base\ndescription: base\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nRead the fixed source.")}}
	if managedMCP && workflow == "quick-code" {
		files = append(files, skillset.PackageFile{Skill: "base", Path: "references/info.md", Data: []byte("abcdef")}, skillset.PackageFile{Skill: "shared", Path: "SKILL.md", Data: []byte("---\nname: shared\ndescription: shared\nmetadata:\n  status: official\n  version: '1.0'\n  roles: [planner]\n  scopes: [core]\n---\nOptional guide.")})
	}
	imported := admin("import-skills", api.AdminRequest{SchemaVersion: "v2", Skills: files})
	activate := func(kind string, response api.Response) {
		t.Helper()
		var ref domain.ArtifactRef
		decodeResult(t, response, &ref)
		admin("activate", api.AdminRequest{SchemaVersion: "v2", Activation: &domain.ActivationRequest{Kind: kind, Scope: "global", Snapshot: ref, ApprovalRef: "test-human-approval", Reason: "fixture policy"}})
	}
	activate("skills", imported)
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "fixture", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"base"}, ContextBudgetBytes: 16384, TimeoutMillis: 10000}}, Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", Requirements: []string{"answer from source"}, RequiredRoles: []string{}, Checks: []domain.CheckSpec{}}}}}}
	settings.Workflows[0].Roles[0].RequireMCP = managedMCP || advisory
	goal := domain.GoalAnswer
	var routing *domain.RoutingRequest
	if workflow != "inquiry" {
		goal = domain.GoalValidated
		intent := "code"
		if workflow == "quick-document" {
			intent = "document"
		}
		routing = &domain.RoutingRequest{Grade: "lean", RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: intent, RequirementsClear: true, SingleSlice: true, NonNormativeConfirmed: intent == "document", Paths: []string{"source.txt"}}}
		w := &settings.Workflows[0]
		w.Name, w.BudgetCalls, w.GateReserve = workflow, 4, 2
		w.Roles[0].Role, w.Roles[0].Mode = "writer", "work"
		w.Steps[0].Role, w.Steps[0].Mutable = "writer", true
		w.Steps[0].Requirements = []string{"update source"}
		w.Steps[0].Checks = []domain.CheckSpec{{ID: "content", Version: "1", Command: "content", Args: []string{"-qx", "changed source answer", "source.txt"}, Required: true, TimeoutMillis: 10000, DefinitionHash: "approved-content-v1"}}
		roles := []string{"reviewer-a"}
		if workflow == "quick-code" {
			roles = append(roles, "reviewer-b")
		}
		w.Steps[0].RequiredRoles = roles
		for _, role := range roles {
			policy := w.Roles[0]
			policy.Role, policy.Mode, policy.ReportSchema = role, "evaluate", "evaluation-v2"
			w.Roles = append(w.Roles, policy)
		}
	}
	if workflow == "dev-feature" {
		settings.Workflows = []domain.WorkflowSettings{daemonDevelopmentSettings()}
		routing.Assessment.SingleSlice = false
		routing.Assessment.Paths = []string{"a.txt", "b.txt"}
	}
	if remoteSync == "goal" {
		goal = domain.GoalSynced
	}
	if os.Getenv("HARNESS_DECISION_FIXTURE") != "" {
		settings.DecisionMarkdown = []string{`<!-- rd-decision {"id":"D-18-MCP","version":"2026-12-12","project":"project","workflow":"inquiry","topic":"managed-completion","state":"approved","source":"docs/DECISION_HISTORY.md","managed_only":true} -->
A private explanation with PRIVATE-NOTE. Require both calls for this inquiry.`}
		settings.DecisionPins = []domain.DecisionPin{pinFixture(t, repo, settings.DecisionMarkdown[0])}
		step := &settings.Workflows[0].Steps[0]
		original := step.Requirements
		step.Requirements = append(slices.Clone(original), settings.DecisionMarkdown[0])
		forged := settings
		forged.DecisionMarkdown, forged.DecisionPins = nil, nil
		if response, e := client.Admin(ctx, "import-settings", api.AdminRequest{SchemaVersion: "v2", Settings: &forged}); e != nil || response.Error == nil {
			t.Fatal("unverified inline decision accepted", e)
		}
		step.Requirements = original
		copied := settings
		copied.DecisionMarkdown = []string{settings.DecisionMarkdown[0] + " changed"}
		if response, e := client.Admin(ctx, "import-settings", api.AdminRequest{SchemaVersion: "v2", Settings: &copied}); e != nil || response.Error == nil {
			t.Fatal("unverified decision copy", response, e)
		}
	}
	activate("settings", admin("import-settings", api.AdminRequest{SchemaVersion: "v2", Settings: &settings}))
	payload, _ := json.Marshal(api.UserGoal{Source: "cli", ExternalKey: "request-1", RepoID: "repo", Text: "explain the source", Payload: "original payload", Goal: goal, Routing: routing})
	request := api.Request{SchemaVersion: "v2", CommandID: "request-1", ProjectID: "project", Payload: payload}
	accepted, err := client.Invoke(ctx, "submit", request)
	if err != nil || accepted.Error != nil {
		t.Fatal(accepted, err)
	}
	var receipt api.RunReceipt
	decodeResult(t, accepted, &receipt)
	duplicate, err := client.Invoke(ctx, "submit", request)
	if err != nil {
		t.Fatal(err)
	}
	var repeated api.RunReceipt
	decodeResult(t, duplicate, &repeated)
	if repeated.RunID != receipt.RunID {
		t.Fatal("duplicate Run")
	}
	syncApproved := false
	var lastStatus domain.RunStatus
	for {
		response, err := client.Control(ctx, "status", api.ControlRequest{SchemaVersion: "v2", RunID: receipt.RunID})
		if err != nil || response.Error != nil {
			t.Fatalf("run/status run=%s mode=%s last=%s context=%v response=%v err=%v", receipt.RunID, remoteSync, lastStatus, ctx.Err(), response.Error, err)
		}
		var status api.RunStatus
		decodeResult(t, response, &status)
		lastStatus = status.Run.Status
		if fileOnly {
			if status.Run.Status == domain.RunDone {
				t.Fatal("file-only incorrectly completed a required MCP inquiry")
			}
			if status.Run.Status == domain.RunWaiting && status.Run.WaitReason == "evidence_unavailable" {
				attempts, e := runtime.store.Attempts(ctx, receipt.RunID)
				if e != nil || len(attempts) != 1 || !attempts[0].CleanupComplete || attempts[0].OutputRef == "" {
					t.Fatal(attempts, e)
				}
				events, err := runtime.store.Events(ctx, receipt.RunID, 0)
				if err != nil || !slices.ContainsFunc(events, func(e domain.Event) bool { return e.Kind == "feedback.received" }) {
					t.Fatal("failure not linked to triage")
				}
				return
			}
		}
		if remoteSync == "goal" && status.Run.Status == domain.RunWaiting && status.Run.WaitReason == "sync_approval" {
			if !syncApproved {
				approveInitialSync(t, ctx, runtime, client, repo, status.Run)
				syncApproved = true
			}
			continue
		}
		// Recovery waits may be visible between durable stop/collect actions.
		// Completion still must occur within the same finite scenario deadline.
		if status.Run.Status == domain.RunWaiting && !slices.Contains([]string{"process_unknown", "cleanup_required", "evidence_unavailable"}, status.Run.WaitReason) && (workflow != "dev-feature" || status.Run.WaitReason != "recovery") {
			logAutomaticFailure(t, ctx, runtime, client, receipt.RunID)
			t.Fatal("automatic path paused", status)
		}
		if restartAtDone && status.Run.Status == domain.RunDone {
			restartAtDone = false
			cancel()
			shutdownErr := <-done
			done = nil
			if shutdownErr != nil {
				t.Fatal("shutdown at done", shutdownErr)
			}
			client.Close()
			runtime, err = openRuntime(ctx, config, io.Discard)
			if err != nil {
				t.Fatal("reopen", err)
			}
			work, cancel = context.WithCancel(context.Background())
			defer cancel()
			done = make(chan error, 1)
			go func() { done <- runtime.serve(work, func(address string) { ready <- address }) }()
			select {
			case address = <-ready:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			client, err = protocol.NewClient("http://"+address, os.Getenv(config.TokenEnv))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			replay, e := client.Invoke(ctx, "submit", request)
			if e != nil || replay.Error != nil {
				t.Fatal(replay, e)
			}
			var got api.RunReceipt
			decodeResult(t, replay, &got)
			attempts, e := runtime.store.Attempts(ctx, receipt.RunID)
			if e != nil || got.RunID != receipt.RunID || len(attempts) != 3 {
				t.Fatal("duplicate work", got.RunID, len(attempts), e)
			}
			continue
		}
		if status.Run.Status == domain.RunDone && status.Cleanup != nil && (status.Cleanup.Status == "complete" || (workflow != "inquiry" && status.Cleanup.Blocker == "workspace:"+string(receipt.RunID)+":awaiting_integration")) {
			break
		}
		select {
		case <-ctx.Done():
			resources, _ := runtime.store.Resources(context.Background(), receipt.RunID)
			t.Fatalf("automatic path stalled: run=%+v cleanup=%+v resources=%+v", status.Run, status.Cleanup, resources)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if workflow != "inquiry" {
		assertMutationRetired(t, ctx, runtime, config, repo, receipt.RunID, workflow, advisory)
		if advisory {
			assertAdvisoryCollected(t, ctx, runtime, receipt.RunID)
		}
		response, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "result", RunID: receipt.RunID}})
		if err != nil || response.Error != nil {
			t.Fatal("validated result delivery", response, err)
		}
		usage, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "usage", RunID: receipt.RunID}})
		if err != nil || usage.Error != nil {
			t.Fatal(usage, err)
		}
		var usageRows []kernel.AttemptUsage
		decodeResult(t, usage, &usageRows)
		if len(usageRows) == 0 || !usageRows[0].Usage.ElapsedMillis.Known || !usageRows[0].Transcript.Valid() {
			t.Fatal(usageRows)
		}
		budgetResponse, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "budget", RunID: receipt.RunID}})
		if err != nil || budgetResponse.Error != nil {
			t.Fatal(budgetResponse, err)
		}
		var budget kernel.RunBudget
		decodeResult(t, budgetResponse, &budget)
		var elapsed int64
		for _, row := range usageRows {
			if !row.Usage.ElapsedMillis.Known {
				t.Fatal("fixture duration unknown", row)
			}
			elapsed += row.Usage.ElapsedMillis.Value
		}
		if budget.ModelTimeMode != "reserved_elapsed" || budget.Calls.Spent != int64(len(usageRows)) || budget.ModelTimeMillis.Spent != elapsed || budget.ModelTimeMillis.Reserved != 0 {
			t.Fatal("usage and aggregate budget diverged", budget, usageRows)
		}
		var result kernel.ValidatedResult
		decodeResult(t, response, &result)
		if result.RunID != receipt.RunID || result.Verification.Result.Result != domain.Pass || result.Candidate.Target.Kind != domain.TargetCommit {
			t.Fatal(result)
		}
		if workflow == "dev-feature" {
			assertDevelopmentResult(t, ctx, runtime, result)
		}
		if integrate {
			assertLocalIntegrationHTTP(t, ctx, runtime, client, repo, result)
		}
		if remoteSync != "" && remoteSync != "goal" {
			assertRemoteSyncHTTP(t, ctx, runtime, client, repo, result, remoteSync == "reconcile")
		}
		for _, check := range onResult {
			check(ctx, runtime, client, result)
		}
		return
	}
	answer, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "result", RunID: receipt.RunID}})
	if err != nil || answer.Error != nil {
		t.Fatal("answer delivery", answer, err)
	}
	raw, err := json.Marshal(answer.Result)
	if err != nil || !bytes.Contains(raw, []byte("fixed source answer")) || !bytes.Contains(raw, []byte("refs/heads/stable")) {
		t.Fatal("answer/source missing", string(raw), err)
	}
	attempts, err := runtime.store.Attempts(ctx, receipt.RunID)
	if err != nil || len(attempts) != 1 || !attempts[0].CleanupComplete {
		t.Fatal("extra AI planning/evaluation or missing collection", attempts, err)
	}
	if managedMCP {
		assertManagedFeedback(t, ctx, runtime, client, receipt.RunID)
		if os.Getenv("HARNESS_DECISION_FIXTURE") != "" {
			response, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "supervision", RunID: receipt.RunID}})
			if err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
			var summary string
			decodeResult(t, response, &summary)
			for _, v := range []string{"D-18-MCP", "2026-12-12", "done", "rd_guide", "rd_submit", "미상", "UTC"} {
				if !strings.Contains(summary, v) {
					t.Fatal(summary)
				}
			}
			for _, v := range []string{"PRIVATE-NOTE", "original payload", os.Getenv(config.TokenEnv), "fixed source answer"} {
				if strings.Contains(summary, v) {
					t.Fatal("leaked private data")
				}
			}
		}
		err := runtime.store.Transact(ctx, func(tx ports.StateTx) error {
			submitted, err := tx.SubmissionForAttempt(ctx, attempts[0].ID)
			if err != nil {
				return err
			}
			if submitted.ID != "mcp-worker-result" {
				return domain.ErrConflict
			}
			return nil
		})
		if err != nil {
			t.Fatal("CLI file fallback replaced MCP submission", err)
		}
	}
	resources, err := runtime.store.Resources(ctx, receipt.RunID)
	if err != nil || len(resources) != 1 || resources[0].State != "removed" {
		t.Fatal(resources, err)
	}
	stable, err := runtime.store.ReadWorkspace(ctx, "stable:project")
	if err != nil || stable.Reservation != "free" || !strings.Contains(stable.Path, "views") {
		t.Fatal(stable, err)
	}
	entries, err := os.ReadDir(filepath.Join(config.StateDir, "processes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "retired" {
			t.Fatalf("completed inquiry left management capture directory: %s", entry.Name())
		}
	}
	if _, err := os.Stat(stable.Path); err != nil {
		t.Fatal("shared view removed", err)
	}
}

func logAutomaticFailure(t *testing.T, ctx context.Context, runtime *daemonRuntime, client *protocol.Client, id domain.RunID) {
	t.Helper()
	response, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "usage", RunID: id}})
	if err != nil || response.Error != nil {
		t.Log("failure evidence unavailable", response, err)
		return
	}
	var rows []kernel.AttemptUsage
	decodeResult(t, response, &rows)
	fs, err := evidencefs.Open(filepath.Join(runtime.config.StateDir, "artifacts"))
	if err != nil {
		t.Log(err)
		return
	}
	defer fs.Close()
	for _, row := range rows {
		raw, err := fs.Read(ctx, row.Transcript)
		if err != nil {
			t.Log("transcript unavailable", row.Transcript, err)
			continue
		}
		var transcript domain.ExecutionTranscript
		if err := json.Unmarshal(raw, &transcript); err != nil {
			t.Log(err)
			continue
		}
		t.Logf("failure evidence transcript=%s role=%s exit=%d stderr=%s", row.Transcript.ID, transcript.Requested.Role, transcript.ExitCode, transcript.Stderr)
	}
}
func decodeResult(t *testing.T, response api.Response, target any) {
	t.Helper()
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.DecodeStrict(raw, target); err != nil {
		t.Fatal(err)
	}
}

func assertManagedFeedback(t *testing.T, ctx context.Context, runtime *daemonRuntime, client *protocol.Client, id domain.RunID) {
	t.Helper()
	events, err := runtime.store.Events(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	var feedbackID string
	count := 0
	for _, event := range events {
		if event.Kind == "feedback.received" {
			feedbackID = event.EntityID
			count++
		}
	}
	if count != 1 {
		t.Fatal("SDK report missing or duplicated", count)
	}
	response, err := client.Invoke(ctx, "read", api.Request{SchemaVersion: "v2", ProjectID: "project", Read: &api.ReadRequest{ResourceType: "feedback", FeedbackID: feedbackID}})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	var record domain.FeedbackRecord
	decodeResult(t, response, &record)
	if record.RunID != id || record.AttemptID == "" || record.InputRef == "" || record.Status != "untriaged" || record.SourceKind != "attempt" || record.Body.Summary != "source observation" {
		t.Fatal(record)
	}
}

func pinFixture(t *testing.T, repo, section string) domain.DecisionPin {
	t.Helper()
	path := "docs/DECISION_HISTORY.md"
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, path), []byte(section+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out []byte
	for _, args := range [][]string{{"add", path}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "-c", "commit.gpgsign=false", "commit", "-m", "approved decision"}, {"rev-parse", "HEAD"}} {
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Dir = repo
		var err error
		out, err = cmd.CombinedOutput()
		if err != nil {
			t.Fatal(string(out), err)
		}
	}
	return domain.DecisionPin{ID: "D-18-MCP", Project: "project", Path: path, OID: strings.TrimSpace(string(out))}
}
