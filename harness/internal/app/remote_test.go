package app_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/app"
	"net/http"
	"net/http/httptest"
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
