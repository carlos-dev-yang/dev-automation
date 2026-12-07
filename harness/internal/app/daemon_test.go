//go:build darwin

package app

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func daemonFixture(t *testing.T) RuntimeConfig {
	t.Helper()
	provider := filepath.Join(t.TempDir(), "provider")
	// Probe fixture only. Any inference attempt fails rather than simulating success.
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'codex-cli fixture'; exit; fi\nif [ \"$1\" = exec ] && [ \"$2\" = --help ]; then echo '--ephemeral --ignore-user-config --json --color --model --config --sandbox --output-schema --output-last-message --cd --skip-git-repo-check'; exit; fi\nexit 80\n"
	if err := os.WriteFile(provider, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HARNESS_TEST_TOKEN", strings.Repeat("a", 40))
	return RuntimeConfig{SchemaVersion: "v2", StateDir: filepath.Join(t.TempDir(), "runtime"), Listen: "127.0.0.1:0", Operator: "owner", TokenEnv: "HARNESS_TEST_TOKEN", PollMillis: 5, ShutdownMillis: 2000, ManagementConcurrency: 2, Provider: ProviderConfig{Executable: provider, Version: "fixture", Models: []string{"fixture"}, Efforts: []string{"low"}}}
}
func TestDaemonServesAuthenticatedRequestsAndReleasesSingletonAfterShutdown(t *testing.T) {
	config := daemonFixture(t)
	runtime, err := openRuntime(context.Background(), config, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() { done <- runtime.serve(ctx, func(address string) { ready <- address }) }()
	var address string
	select {
	case address = <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("not ready")
	}
	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+address+"/v1/run/status", strings.NewReader(`{"schema_version":"v2","run_id":"missing"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv(config.TokenEnv))
	req.Header.Set("Content-Type", "application/json")
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatal(response.StatusCode)
	}
	if second, err := openRuntime(ctx, config, io.Discard); err == nil {
		second.close()
		t.Fatal("duplicate daemon")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not join")
	}
	lock, err := daemonlock.Acquire(config.StateDir)
	if err != nil {
		t.Fatal("singleton leaked", err)
	}
	lock.Close()
}
func TestDaemonFailedProbeUnwindsAndRuntimeInsideRepositoryIsRejected(t *testing.T) {
	config := daemonFixture(t)
	config.Provider.Version = "different"
	if runtime, err := openRuntime(context.Background(), config, io.Discard); err == nil {
		runtime.close()
		t.Fatal("unverified provider accepted")
	}
	lock, err := daemonlock.Acquire(config.StateDir)
	if err != nil {
		t.Fatal("startup leaked singleton", err)
	}
	lock.Close()
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	config.StateDir = filepath.Join(repo, "runtime")
	if _, err := openRuntime(context.Background(), config, io.Discard); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("repository runtime accepted", err)
	}
	if _, err := os.Stat(config.StateDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("runtime created before validation")
	}
}

func TestDaemonAdminRegistersObservedProjectAndRejectsDifferentWorkspaceRoot(t *testing.T) {
	config := daemonFixture(t)
	runtime, err := openRuntime(context.Background(), config, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.close()
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-b", "stable"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@invalid", "commit", "--allow-empty", "-m", "baseline"}} {
		command := exec.Command("/usr/bin/git", args...)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatal(string(output), err)
		}
	}
	server := httptest.NewServer(runtime.handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, os.Getenv(config.TokenEnv))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	request := api.AdminRequest{SchemaVersion: "v2", Project: &domain.ProjectRegistration{ID: "project", RepoID: "repo", RepoPath: repo, StableRef: "refs/heads/stable"}}
	response, err := client.Admin(context.Background(), "register-project", request)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	project, err := runtime.store.ReadProject(context.Background(), "project")
	if err != nil || project.Owner != "owner" || project.StableRef != "refs/heads/stable" || project.CommonDir == "" {
		t.Fatal(project, err)
	}
	request.Project.WorkspaceRoot = t.TempDir()
	response, err = client.Admin(context.Background(), "register-project", request)
	if err != nil || response.Error == nil || response.Error.Code != "unsupported" {
		t.Fatal("unassembled provider root accepted", response, err)
	}
}
