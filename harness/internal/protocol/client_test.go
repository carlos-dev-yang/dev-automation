package protocol_test

import (
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientPreservesCommonResponseAndDoesNotForwardCredentialsOnRedirect(t *testing.T) {
	token := strings.Repeat("s", 32)
	service := &recordedAPI{}
	auth, err := protocol.OperatorAuth("owner", token)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(service, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	reply, err := client.Invoke(context.Background(), "submit", api.Request{SchemaVersion: "v2", CommandID: "one", Payload: json.RawMessage(`{"text":"work"}`)})
	if err != nil || reply.Error != nil || reply.CommandID != "one" {
		t.Fatalf("lost API contract: %+v %v", reply, err)
	}
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	redirectClient, err := protocol.NewClient(redirect.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	defer redirectClient.Close()
	if _, err := redirectClient.Invoke(context.Background(), "read", api.Request{SchemaVersion: "v2"}); err == nil || redirected.Load() {
		t.Fatal("redirect forwarded bearer or invented success", err)
	}
	for _, bad := range []string{"http://example.com", "http://0.0.0.0:80", "http://user@127.0.0.1:80", "http://127.0.0.1:80/?token=hidden"} {
		if c, err := protocol.NewClient(bad, token); err == nil {
			c.Close()
			t.Fatal("unsupported endpoint accepted", bad)
		}
	}
}
