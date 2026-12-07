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

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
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
	if err != nil || !bytes.Contains(prompt, []byte("original payload")) || value("-s") != "read-only" || value("-m") != "fixture" || os.Getenv("RD_ATTEMPT_TOKEN") == "" {
		os.Exit(41)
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
	config := daemonFixture(t)
	config.DefaultGrade = "lean"
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HARNESS_PROVIDER_HELPER", binary)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	config.Provider.EnvNames = []string{"HARNESS_PROVIDER_HELPER", "GORACE"}
	script, err := os.ReadFile(config.Provider.Executable)
	if err != nil {
		t.Fatal(err)
	}
	script = bytes.Replace(script, []byte("exit 80"), []byte(`exec "$HARNESS_PROVIDER_HELPER" -test.run=^TestDaemonProviderProcess$ -- "$@"`), 1)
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
	runtime, err := openRuntime(context.Background(), config, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	work, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() { done <- runtime.serve(work, func(address string) { ready <- address }) }()
	defer func() {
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
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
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
	imported := admin("import-skills", api.AdminRequest{SchemaVersion: "v2", Skills: []skillset.PackageFile{{Skill: "base", Path: "SKILL.md", Data: []byte("---\nname: base\ndescription: base\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nRead the fixed source.")}}})
	activate := func(kind string, response api.Response) {
		t.Helper()
		var ref domain.ArtifactRef
		decodeResult(t, response, &ref)
		admin("activate", api.AdminRequest{SchemaVersion: "v2", Activation: &domain.ActivationRequest{Kind: kind, Scope: "global", Snapshot: ref, ApprovalRef: "test-human-approval", Reason: "fixture policy"}})
	}
	activate("skills", imported)
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "fixture", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"base"}, ContextBudgetBytes: 16384, TimeoutMillis: 10000}}, Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", Requirements: []string{"answer from source"}, RequiredRoles: []string{}, Checks: []domain.CheckSpec{}}}}}}
	activate("settings", admin("import-settings", api.AdminRequest{SchemaVersion: "v2", Settings: &settings}))
	payload, _ := json.Marshal(api.UserGoal{Source: "cli", ExternalKey: "request-1", RepoID: "repo", Text: "explain the source", Payload: "original payload", Goal: domain.GoalAnswer})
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
	for {
		response, err := client.Control(ctx, "status", api.ControlRequest{SchemaVersion: "v2", RunID: receipt.RunID})
		if err != nil || response.Error != nil {
			t.Fatal(response, err)
		}
		var status api.RunStatus
		decodeResult(t, response, &status)
		if status.Run.Status == domain.RunWaiting {
			t.Fatal("automatic path paused", status)
		}
		if status.Run.Status == domain.RunDone && status.Cleanup != nil && status.Cleanup.Status == "complete" {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("automatic path stalled", status)
		case <-time.After(10 * time.Millisecond):
		}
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
