package app_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/app"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIUsesDaemonAndWorkerCredentialCannotFallBackToOperator(t *testing.T) {
	token := strings.Repeat("o", 32)
	t.Setenv("TEST_OPERATOR_TOKEN", token)
	t.Setenv("RD_ATTEMPT_TOKEN", "")
	authorization := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization <- r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"schema_version":"v2","error":{"code":"unauthorized","message":"worker cannot use user intake"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"schema_version":"v2","command_id":"one","result":{"run_id":"durable-run","status":"planning","version":1}}`))
	}))
	defer server.Close()
	args := []string{"submit", "--endpoint", server.URL, "--token-env", "TEST_OPERATOR_TOKEN"}
	body := `{"schema_version":"v2","command_id":"one","project_id":"p","payload":{"text":"do work"}}`
	var output, logs bytes.Buffer
	if code := app.RunCLI(context.Background(), args, strings.NewReader(body), &output, &logs); code != 0 || !strings.Contains(output.String(), "durable-run") {
		t.Fatalf("daemon CLI: %d %s %s", code, output.String(), logs.String())
	}
	if auth := <-authorization; auth != "Bearer "+token {
		t.Fatal("operator authentication lost")
	}
	t.Setenv("RD_ATTEMPT_TOKEN", "worker-token")
	output.Reset()
	if code := app.RunCLI(context.Background(), args, strings.NewReader(body), &output, &logs); code != 2 || !strings.Contains(output.String(), "unauthorized") {
		t.Fatal("worker borrowed configured operator token")
	}
	if auth := <-authorization; auth != "Bearer worker-token" {
		t.Fatal("operator fallback from worker context")
	}
	if strings.Contains(output.String()+logs.String(), token) {
		t.Fatal("credential printed")
	}
}

func TestRunControlCLIUsesSeparateUserEndpoint(t *testing.T) {
	t.Setenv("RD_ATTEMPT_TOKEN", "")
	t.Setenv("TEST_OPERATOR_TOKEN", strings.Repeat("s", 32))
	paths := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		_, _ = w.Write([]byte(`{"schema_version":"v2","result":{"run":{"id":"run","status":"stopping"}}}`))
	}))
	defer server.Close()
	args := []string{"run", "cancel", "--endpoint", server.URL, "--token-env", "TEST_OPERATOR_TOKEN"}
	body := `{"schema_version":"v2","run_id":"run"}`
	var output, logs bytes.Buffer
	if code := app.RunCLI(context.Background(), args, strings.NewReader(body), &output, &logs); code != 0 || !strings.Contains(output.String(), "stopping") {
		t.Fatalf("control: %d %s %s", code, output.String(), logs.String())
	}
	if path := <-paths; path != "/v1/run/cancel" {
		t.Fatal(path)
	}
	t.Setenv("RD_ATTEMPT_TOKEN", "worker-token")
	output.Reset()
	if code := app.RunCLI(context.Background(), args, strings.NewReader(body), &output, &logs); code != 2 {
		t.Fatal("worker used user controls")
	}
	select {
	case path := <-paths:
		t.Fatal("worker control reached server", path)
	default:
	}
}

func TestAdminCLIImportsLocalSkillBytesWithoutActivatingOrForwardingHostPath(t *testing.T) {
	t.Setenv("RD_ATTEMPT_TOKEN", "")
	t.Setenv("TEST_OPERATOR_TOKEN", strings.Repeat("s", 32))
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "base"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "base", "SKILL.md"), []byte("---\nname: base\ndescription: base\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nFrozen body"), 0600); err != nil {
		t.Fatal(err)
	}
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		received <- r.URL.Path + " " + string(body)
		_, _ = w.Write([]byte(`{"schema_version":"v2","result":{"id":"snapshot"}}`))
	}))
	defer server.Close()
	args := []string{"admin", "import-skills", "--endpoint", server.URL, "--token-env", "TEST_OPERATOR_TOKEN", "--skills-root", root}
	var output, logs bytes.Buffer
	if code := app.RunCLI(context.Background(), args, strings.NewReader(""), &output, &logs); code != 0 {
		t.Fatalf("import: %d %s", code, output.String())
	}
	request := <-received
	if !strings.HasPrefix(request, "/v1/admin/import-skills ") || strings.Contains(request, root) || strings.Contains(request, "activation") || !strings.Contains(request, `"skill":"base"`) {
		t.Fatal("wrong import authority", request)
	}
	t.Setenv("RD_ATTEMPT_TOKEN", "worker")
	output.Reset()
	if code := app.RunCLI(context.Background(), args, strings.NewReader(""), &output, &logs); code != 2 {
		t.Fatal("worker admin accepted")
	}
	select {
	case <-received:
		t.Fatal("worker reached server")
	default:
	}
}

func TestCleanupCLIUsesCommonControlWithoutWorkerAuthority(t *testing.T) {
	t.Setenv("RD_ATTEMPT_TOKEN", "")
	t.Setenv("TEST_OPERATOR_TOKEN", strings.Repeat("s", 32))
	paths := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		_, _ = w.Write([]byte(`{"schema_version":"v2","result":{"cleanup":{"status":"blocked"}}}`))
	}))
	defer server.Close()
	for _, sub := range []string{"status", "retry"} {
		args := []string{"run", "cleanup", sub, "--endpoint", server.URL, "--token-env", "TEST_OPERATOR_TOKEN"}
		var output, logs bytes.Buffer
		body := `{"schema_version":"v2","run_id":"run"}`
		if code := app.RunCLI(context.Background(), args, strings.NewReader(body), &output, &logs); code != 0 {
			t.Fatalf("cleanup %s: %d %s %s", sub, code, output.String(), logs.String())
		}
		want := "/v1/run/status"
		if sub == "retry" {
			want = "/v1/run/retry_cleanup"
		}
		if path := <-paths; path != want {
			t.Fatal(path)
		}
	}
	t.Setenv("RD_ATTEMPT_TOKEN", "worker")
	var output, logs bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"run", "cleanup", "retry", "--endpoint", server.URL}, strings.NewReader(`{}`), &output, &logs); code != 2 {
		t.Fatal("worker obtained cleanup control")
	}
	select {
	case path := <-paths:
		t.Fatal("worker reached control", path)
	default:
	}
}
