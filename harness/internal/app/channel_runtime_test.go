//go:build darwin

package app

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
)

func TestDaemonChannelCompositionAndFailedStartupRelease(t *testing.T) {
	for _, mode := range []string{"ready", "identity_failure", "later_probe_failure"} {
		t.Run(mode, func(t *testing.T) {
			config := daemonFixture(t)
			config.ChannelProvider = &ChannelProviderConfig{Provider: "telegram", AccountID: "123", TokenEnv: "TEST_CHANNEL_TOKEN"}
			t.Setenv(config.ChannelProvider.TokenEnv, "123:fixture_private_token")
			p := &channelProviderFixture{}
			if mode == "identity_failure" {
				p.verifyError = errors.New("identity mismatch")
			}
			if mode == "later_probe_failure" {
				config.Provider.Version = "different"
			}
			script, err := os.ReadFile(config.Provider.Executable)
			if err != nil {
				t.Fatal(err)
			}
			script = []byte(strings.Replace(string(script), "#!/bin/sh\n", "#!/bin/sh\nif [ -n \"$TEST_CHANNEL_TOKEN\" ]; then exit 81; fi\n", 1))
			if err := os.WriteFile(config.Provider.Executable, script, 0700); err != nil {
				t.Fatal(err)
			}
			runtime, err := openRuntimeWithChannelFactory(t.Context(), config, io.Discard, func(_, _ string) (channelProvider, error) { return p, nil })
			if mode == "ready" {
				if err != nil {
					t.Fatal("verified channel failed to compose or secret reached worker probe", err)
				}
				for _, request := range []struct{ action, body string }{
					{"dispatch-channel-delivery", `{"schema_version":"v2","channel_delivery":{"delivery_id":"missing","version":1}}`},
					{"dispatch-channel-reply", `{"schema_version":"v2","channel_reply":{"reply_id":"missing","version":1}}`},
				} {
					req := httptest.NewRequest(http.MethodPost, "/v1/admin/"+request.action, strings.NewReader(request.body))
					req.Header.Set("Authorization", "Bearer "+os.Getenv(config.TokenEnv))
					req.Header.Set("Content-Type", "application/json")
					response := httptest.NewRecorder()
					runtime.handler.ServeHTTP(response, req)
					if response.Code != http.StatusNotFound {
						t.Fatalf("configured dispatch did not reach authority: %d %s", response.Code, response.Body.String())
					}
				}
				if err := runtime.close(); err != nil {
					t.Fatal(err)
				}
			} else if err == nil || runtime != nil {
				t.Fatal("failed startup exposed runtime")
			}
			if !p.verified || !p.closed {
				t.Fatalf("provider lifecycle leaked: %+v", p)
			}
			lock, err := daemonlock.Acquire(config.StateDir)
			if err != nil {
				t.Fatal("startup/shutdown retained singleton", err)
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
