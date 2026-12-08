//go:build darwin

package app

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func registerDaemonChannel(t *testing.T, r *daemonRuntime) (*kernel.Service, domain.ChannelIdentity) {
	t.Helper()
	repo, root := t.TempDir(), t.TempDir()
	if err := r.store.Transact(t.Context(), func(tx ports.StateTx) error {
		return tx.InsertProject(t.Context(), domain.Project{ID: "notification", Owner: r.config.Operator, RepoID: "notification-repo", RepoPath: repo, CommonDir: filepath.Join(repo, ".git"), StableRef: "refs/heads/stable", WorkspaceRoot: root, CreatedAt: time.Now().UnixMilli()})
	}); err != nil {
		t.Fatal(err)
	}
	svc := kernel.New(r.store, kernel.WithOperators([]string{r.config.Operator}))
	scope := domain.ChannelIdentity{Channel: "telegram", AccountID: "123", ConversationID: "456", ExternalActorID: "456"}
	if _, err := svc.SetChannelBinding(t.Context(), r.config.Operator, domain.ChannelBindingCommand{CommandID: "bind", Identity: scope, ProjectID: "notification", Enabled: true, Reason: "test notification lifecycle"}); err != nil {
		t.Fatal(err)
	}
	return svc, scope
}

func pendingDaemonNotice(t *testing.T, r *daemonRuntime) string {
	t.Helper()
	svc, scope := registerDaemonChannel(t, r)
	receipt, err := svc.SubmitChannelGoal(t.Context(), r.config.Operator, domain.ChannelGoalRequest{ExpectedBindingRevision: 1, Goal: domain.GoalAnswer, Envelope: domain.InboundEnvelope{Identity: scope, MessageID: "5", Text: "/ask fixture", Payload: `{"fixture":true}`, ReceivedAt: time.Now().UnixMilli()}})
	if err != nil {
		t.Fatal(err)
	}
	// This fixture exercises channel lifecycle, not paid execution. Preserve a
	// waiting Run with no Attempt so the real dispatcher cannot launch a worker.
	if err := r.store.Transact(t.Context(), func(tx ports.StateTx) error {
		run, err := tx.ReadRun(t.Context(), receipt.RunID)
		if err != nil {
			return err
		}
		run.Status, run.WaitReason = domain.RunWaiting, "budget"
		return tx.CASRun(t.Context(), run, run.Version)
	}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.MaterializeChannelNotifications(t.Context(), r.config.Operator, "123")
	if err != nil || len(result.Prepared) != 1 {
		t.Fatal(result, err)
	}
	return result.Prepared[0]
}

func TestDaemonNotificationsAreOptionalAndFailureKeepsHTTPAvailable(t *testing.T) {
	for _, mode := range []string{"disabled", "sent", "rate_limit"} {
		t.Run(mode, func(t *testing.T) {
			c := pollingConfig(t)
			c.ChannelProvider.ReceiveEnabled = false
			c.ChannelProvider.NotifyEnabled = mode != "disabled"
			var sends atomic.Int32
			sent := make(chan struct{})
			p := &channelProviderFixture{send: func(_ context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
				if sends.Add(1) == 1 {
					close(sent)
				}
				if mode == "rate_limit" {
					return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "not_sent", FailureCode: "rate_limited", RetryAfterSeconds: 120}, nil
				}
				return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "sent", ExternalMessageID: "9"}, nil
			}}
			var logs bytes.Buffer
			r, err := openRuntimeWithChannelFactory(t.Context(), c, &logs, func(string, string) (channelProvider, error) { return p, nil })
			if err != nil {
				t.Fatal(err)
			}
			id := pendingDaemonNotice(t, r)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ready, done := make(chan string, 1), make(chan error, 1)
			go func() { done <- r.serve(ctx, func(address string) { ready <- address }) }()
			var address string
			select {
			case address = <-ready:
			case err := <-done:
				t.Fatal(err)
			case <-time.After(5 * time.Second):
				t.Fatal("daemon not ready")
			}
			if mode != "disabled" {
				select {
				case <-sent:
				case <-time.After(3 * time.Second):
					t.Fatal("pending notification not sent")
				}
			}
			if mode == "rate_limit" {
				select {
				case <-r.notificationsJoined:
				case <-time.After(time.Second):
					t.Fatal("rate limit did not suspend notification loop")
				}
			}
			client := &http.Client{Timeout: time.Second}
			defer client.CloseIdleConnections()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+address+"/v1/run/status", strings.NewReader(`{"schema_version":"v2","run_id":"missing"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+os.Getenv(c.TokenEnv))
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatal(resp.StatusCode)
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("notification loop did not join")
			}
			if !p.closed || mode == "disabled" && sends.Load() != 0 || mode != "disabled" && sends.Load() != 1 {
				t.Fatal(p.closed, sends.Load())
			}
			if mode == "rate_limit" && (!strings.Contains(logs.String(), "channel notifications suspended") || !strings.Contains(logs.String(), `"retry_after_seconds":120`) || !strings.Contains(logs.String(), id)) {
				t.Fatal("suspension evidence missing", logs.String())
			}
			if strings.Contains(logs.String(), "fixture_private_token") {
				t.Fatal("secret logged")
			}
		})
	}
}

func TestDaemonRetainsOwnershipUntilNonCooperativeNotifierJoins(t *testing.T) {
	c := pollingConfig(t)
	c.ChannelProvider.ReceiveEnabled = false
	c.ChannelProvider.NotifyEnabled = true
	c.ShutdownMillis = 100
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	p := &channelProviderFixture{send: func(_ context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
		close(entered)
		<-release
		return domain.ChannelDeliveryObservation{ClaimID: d.ClaimID, Outcome: "unknown", FailureCode: "transport_error"}, nil
	}}
	r, err := openRuntimeWithChannelFactory(t.Context(), c, io.Discard, func(string, string) (channelProvider, error) { return p, nil })
	if err != nil {
		t.Fatal(err)
	}
	pendingDaemonNotice(t, r)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.serve(ctx, nil) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("send did not begin")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("unjoined notifier reported clean close")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown exceeded drain")
	}
	if p.closed {
		t.Fatal("provider closed during send")
	}
	if lock, err := daemonlock.Acquire(c.StateDir); err == nil {
		lock.Close()
		t.Fatal("unjoined notifier released singleton")
	}
	once.Do(func() { close(release) })
	select {
	case <-r.notificationsJoined:
	case <-time.After(time.Second):
		t.Fatal("notifier failed to join")
	}
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	lock, err := daemonlock.Acquire(c.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}
