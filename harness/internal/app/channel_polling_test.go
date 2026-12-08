//go:build darwin

package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func pollingConfig(t *testing.T) RuntimeConfig {
	t.Helper()
	c := daemonFixture(t)
	c.ChannelProvider = &ChannelProviderConfig{Provider: "telegram", AccountID: "123", TokenEnv: "TEST_CHANNEL_TOKEN", ReceiveEnabled: true}
	t.Setenv("TEST_CHANNEL_TOKEN", "123:fixture_private_token")
	return c
}

func TestDaemonChannelPollingIsOptionalAndSuspensionKeepsHTTPAvailable(t *testing.T) {
	for _, mode := range []string{"disabled", "active", "suspended"} {
		t.Run(mode, func(t *testing.T) {
			c := pollingConfig(t)
			c.ChannelProvider.ReceiveEnabled = mode != "disabled"
			var calls atomic.Int32
			entered := make(chan struct{})
			p := &channelProviderFixture{receive: func(ctx context.Context, offset int64) ([]domain.ChannelUpdate, error) {
				call := calls.Add(1)
				if mode != "active" {
					return nil, &domain.ChannelPollFailure{Code: "poll_conflict"}
				}
				if call == 1 {
					if offset != 0 {
						t.Error("unexpected initial offset", offset)
					}
					return []domain.ChannelUpdate{{Channel: "telegram", AccountID: "123", Sequence: 4, ReceivedAt: time.Now().UnixMilli(), Payload: `{"update_id":4}`, RejectionCode: "unsupported_update"}}, nil
				}
				if offset != 5 {
					t.Error("next poll did not use durable receipt", offset)
				}
				close(entered)
				<-ctx.Done()
				return nil, ctx.Err()
			}}
			var logs bytes.Buffer
			runtime, err := openRuntimeWithChannelFactory(t.Context(), c, &logs, func(_, _ string) (channelProvider, error) { return p, nil })
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ready, done := make(chan string, 1), make(chan error, 1)
			go func() { done <- runtime.serve(ctx, func(address string) { ready <- address }) }()
			var address string
			select {
			case address = <-ready:
			case err := <-done:
				t.Fatal(err)
			case <-time.After(5 * time.Second):
				t.Fatal("daemon not ready")
			}
			if mode == "active" {
				select {
				case <-entered:
				case <-time.After(3 * time.Second):
					t.Fatal("receiver did not repeat after durable receipt")
				}
				if err := runtime.store.Transact(t.Context(), func(tx ports.StateTx) error {
					cursor, err := tx.ReadChannelCursor(t.Context(), "123")
					if err == nil && cursor.NextOffset != 5 {
						t.Error(cursor)
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "suspended" {
				select {
				case <-runtime.receptionJoined:
				case <-time.After(time.Second):
					t.Fatal("permanent error did not suspend")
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
			response, err := client.Do(req)
			if err != nil {
				t.Fatal("channel state stopped HTTP", err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusNotFound {
				t.Fatal(response.StatusCode)
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("receiver did not join")
			}
			if !p.closed || mode == "disabled" && calls.Load() != 0 {
				t.Fatal("provider lifecycle/optional boundary", p.closed, calls.Load())
			}
			if mode == "suspended" && (!strings.Contains(logs.String(), "channel reception suspended") || !strings.Contains(logs.String(), "poll_conflict")) {
				t.Fatal("suspension invisible", logs.String())
			}
			if strings.Contains(logs.String(), "fixture_private_token") {
				t.Fatal("credential logged")
			}
			lock, err := daemonlock.Acquire(c.StateDir)
			if err != nil {
				t.Fatal("singleton leaked", err)
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDaemonRetainsOwnershipUntilNonCooperativeReceiverJoins(t *testing.T) {
	c := pollingConfig(t)
	c.ShutdownMillis = 100
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	p := &channelProviderFixture{receive: func(context.Context, int64) ([]domain.ChannelUpdate, error) {
		close(entered)
		<-release
		return nil, nil
	}}
	runtime, err := openRuntimeWithChannelFactory(t.Context(), c, io.Discard, func(_, _ string) (channelProvider, error) { return p, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runtime.serve(ctx, nil) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("receiver not started")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("unjoined receiver reported clean shutdown")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown exceeded finite drain")
	}
	if p.closed {
		t.Fatal("provider closed while receiver still used it")
	}
	if lock, err := daemonlock.Acquire(c.StateDir); err == nil {
		lock.Close()
		t.Fatal("unjoined receiver released singleton")
	}
	once.Do(func() { close(release) })
	select {
	case <-runtime.receptionJoined:
	case <-time.After(time.Second):
		t.Fatal("receiver failed to finish")
	}
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}
	lock, err := daemonlock.Acquire(c.StateDir)
	if err != nil {
		t.Fatal("joined runtime still quarantined", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}
