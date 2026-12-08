package protocol_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

type delayedServerChecks struct {
	recordedAPI
	action string
	delay  time.Duration
}

func (s *delayedServerChecks) Control(ctx context.Context, action string, _ api.ControlRequest, _ api.Principal) (any, error) {
	expected := s.action
	if expected == "" {
		expected = "observe_server_checks"
	}
	if action != expected {
		return nil, domain.ErrUnsupported
	}
	delay := s.delay
	if delay == 0 {
		delay = 11 * time.Second
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return map[string]string{"scope": "policy_and_server_status_checks"}, nil
	}
}

func TestServerChecksResponseOutlivesOrdinaryHeaderDeadlineButHonorsCancellation(t *testing.T) {
	token := strings.Repeat("s", 32)
	auth, err := protocol.OperatorAuth("owner", token)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(&delayedServerChecks{}, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Config.WriteTimeout = 50 * time.Millisecond
	server.Start()
	defer server.Close()
	client, err := protocol.NewClient(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 14*time.Second)
	defer cancel()
	req := api.ControlRequest{SchemaVersion: "v2", RunID: "one"}
	response, err := client.Control(ctx, "observe_server_checks", req)
	if err != nil || response.Error != nil {
		t.Fatal("read budget exceeds transport deadline", response, err)
	}
	short, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	start := time.Now()
	if _, err := client.Control(short, "observe_server_checks", req); err == nil || time.Since(start) > time.Second {
		t.Fatal("caller cancellation ignored", err)
	}
}

func TestPRReadyResponseUsesBoundedServerCheckDeadline(t *testing.T) {
	token := strings.Repeat("s", 32)
	auth, err := protocol.OperatorAuth("owner", token)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(&delayedServerChecks{action: "accept_pr_ready", delay: 100 * time.Millisecond}, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Config.WriteTimeout = 10 * time.Millisecond
	server.Start()
	defer server.Close()
	client, err := protocol.NewClient(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	response, err := client.Control(t.Context(), "accept_pr_ready", api.ControlRequest{SchemaVersion: "v2", RunID: "one"})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
}
