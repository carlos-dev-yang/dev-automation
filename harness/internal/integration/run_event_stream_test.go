package integration_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func nextRunEvent(t *testing.T, scanner *bufio.Scanner) domain.EventNotice {
	t.Helper()
	var id string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "id: ") {
			id = strings.TrimPrefix(line, "id: ")
		}
		if strings.HasPrefix(line, "data: ") {
			var notice domain.EventNotice
			if err := domain.DecodeStrict([]byte(strings.TrimPrefix(line, "data: ")), &notice); err != nil {
				t.Fatal(err)
			}
			if id != strconv.FormatInt(notice.Sequence, 10) {
				t.Fatal("cursor does not match event", id, notice)
			}
			return notice
		}
	}
	t.Fatal("missing event", scanner.Err())
	return domain.EventNotice{}
}

func TestRunEventStreamReconnectAndDrainDoNotCancelOrReplayWork(t *testing.T) {
	store, svc, run, _ := eventRuns(t)
	common := api.NewManaged(svc, func() { t.Error("stream woke execution") })
	token := strings.Repeat("x", 32)
	auth, err := protocol.OperatorAuth("owner", token)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	returned := make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { returned <- struct{}{} }()
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(handler.CloseEventStreams)
	client := &http.Client{Timeout: 8 * time.Second}
	connect := func(last string) (*http.Response, context.CancelFunc) {
		ctx, cancel := context.WithCancel(t.Context())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/events?run_id="+string(run.ID)+"&after=0", nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if last != "" {
			req.Header.Set("Last-Event-ID", last)
		}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		return resp, cancel
	}
	resp, cancel := connect("")
	defer cancel()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal(resp.Status, resp.Header)
	}
	first := nextRunEvent(t, bufio.NewScanner(resp.Body))
	if first.Kind != "run.accepted" || first.RunID != run.ID {
		t.Fatal(first)
	}
	cancel()
	resp.Body.Close()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("disconnected subscriber still active")
	}
	resp, cancel = connect(strconv.FormatInt(first.Sequence, 10))
	defer cancel()
	defer resp.Body.Close()
	if err := store.Transact(t.Context(), func(tx ports.StateTx) error {
		return tx.AppendEvent(t.Context(), domain.Event{RunID: run.ID, Kind: "decision.available", EntityID: "decision\nnot-a-frame", Payload: "private-log", CreatedAt: 2})
	}); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(resp.Body)
	next := nextRunEvent(t, scanner)
	if next.Sequence <= first.Sequence || next.Kind != "decision.available" || next.EntityID != "decision\nnot-a-frame" {
		t.Fatal(next)
	}
	handler.CloseEventStreams()
	for scanner.Scan() {
	}
	if err := scanner.Err(); err != nil {
		t.Fatal("server did not end stream cleanly", err)
	}
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("draining subscriber still active")
	}
	current, err := store.ReadRun(t.Context(), run.ID)
	if err != nil || !reflect.DeepEqual(current, run) {
		t.Fatal(current, err)
	}
	attempts, err := store.Attempts(t.Context(), run.ID)
	if err != nil || len(attempts) != 0 {
		t.Fatal(attempts, err)
	}
	resp, cancel = connect(strconv.FormatInt(next.Sequence, 10))
	defer cancel()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("draining server accepted new stream", resp.Status)
	}
}

func TestRunEventHTTPAuthorizesBeforeStreamingAndSharesJSONPage(t *testing.T) {
	_, svc, run, _ := eventRuns(t)
	common := api.NewManaged(svc, nil)
	auth := func(_ context.Context, token string) (api.Principal, error) {
		switch token {
		case "owner":
			return api.Principal{Actor: "owner"}, nil
		case "other":
			return api.Principal{Actor: "other"}, nil
		case "worker":
			return api.Principal{AttemptToken: "worker"}, nil
		}
		return api.Principal{}, domain.ErrUnauthorized
	}
	h, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	defer h.CloseEventStreams()
	for _, tc := range []struct {
		token, query, last string
		status             int
	}{
		{"other", "", "", 403}, {"worker", "", "", 403}, {"invalid", "", "", 401},
		{"owner", "&after=-1", "", 400}, {"owner", "&after=0&after=1", "", 400}, {"owner", "&unknown=1", "", 400},
		{"owner", "", "-1", 400}, {"owner", "", "9223372036854775808", 400},
	} {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/events?run_id="+string(run.ID)+tc.query, nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			if tc.last != "" {
				req.Header.Set("Last-Event-ID", tc.last)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status || w.Header().Get("Content-Type") == "text/event-stream" {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	body, err := json.Marshal(api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Events: &domain.RunEventQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/run/events", strings.NewReader(string(body)))
	req.Header.Set("Authorization", "Bearer owner")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"run.accepted"`) || strings.Contains(w.Body.String(), `"payload"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
