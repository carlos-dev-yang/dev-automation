package github

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func publishCheckRequest() domain.RemoteCheckPublishRequest {
	return domain.RemoteCheckPublishRequest{Repository: requestFixture().Repository, HeadOID: testOID, AppID: 73, Name: "harness/acceptance", ExternalID: "run:approval:contract", Conclusion: "success", Summary: "Verified fixed candidate and contract"}
}
func TestPublishCheckPinsPayloadAndConfirmsProviderSource(t *testing.T) {
	var _ ports.RemoteCheckPublisher = (*Client)(nil)
	for _, conclusion := range []string{"success", "failure"} {
		t.Run(conclusion, func(t *testing.T) {
			check, suite := checkFixture()
			check["conclusion"] = conclusion
			suite["conclusion"] = conclusion
			var posts atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/fixture/project":
					if r.Method != http.MethodGet {
						t.Error(r.Method)
					}
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case "/repos/fixture/project/check-runs":
					posts.Add(1)
					if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
						t.Error("unexpected write", r.Method)
					}
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if body["head_sha"] != testOID || body["name"] != "harness/acceptance" || body["external_id"] != "run:approval:contract" || body["status"] != "completed" || body["conclusion"] != conclusion {
						t.Error("unbound request", body)
					}
					output, ok := body["output"].(map[string]any)
					if !ok || output["summary"] != "Verified fixed candidate and contract" || output["title"] != "harness/acceptance" {
						t.Error("unexpected output", body)
					}
					if len(body) != 6 {
						t.Error("unexpected write fields", body)
					}
					w.WriteHeader(http.StatusCreated)
					json.NewEncoder(w).Encode(check)
				case "/repos/fixture/project/check-suites/11":
					if r.Method != http.MethodGet {
						t.Error(r.Method)
					}
					json.NewEncoder(w).Encode(suite)
				default:
					t.Errorf("unexpected endpoint %s", r.URL)
					http.NotFound(w, r)
				}
			})
			request := publishCheckRequest()
			request.Conclusion = conclusion
			result, err := c.PublishCheck(t.Context(), request)
			if err != nil || result.CheckID != 7 || result.Observation == nil || !result.Observation.Valid() || result.Observation.AppID != request.AppID || result.Observation.Conclusion != conclusion || posts.Load() != 1 {
				t.Fatal(result, err, posts.Load())
			}
		})
	}
}
func TestPublishCheckRejectsBeforePostAndNeverRetriesUncertainWrite(t *testing.T) {
	for _, mode := range []string{"missing_token", "wrong_repository", "invalid_input", "lost_response", "wrong_app", "wrong_head", "wrong_external_id", "suite_failure", "missing_id"} {
		t.Run(mode, func(t *testing.T) {
			check, suite := checkFixture()
			var posts atomic.Int32
			switch mode {
			case "wrong_app":
				check["app"] = map[string]any{"id": 74}
				suite["app"] = map[string]any{"id": 74}
			case "wrong_head":
				check["head_sha"] = resultOID
				suite["head_sha"] = resultOID
			case "wrong_external_id":
				check["external_id"] = "other-contract"
			case "missing_id":
				delete(check, "id")
			}
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/fixture/project":
					id := 42
					if mode == "wrong_repository" {
						id = 43
					}
					json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": "fixture/project"})
				case "/repos/fixture/project/check-runs":
					posts.Add(1)
					w.WriteHeader(http.StatusCreated)
					if mode == "lost_response" {
						w.Write([]byte(`{"id":`))
						return
					}
					json.NewEncoder(w).Encode(check)
				case "/repos/fixture/project/check-suites/11":
					if mode == "suite_failure" {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					json.NewEncoder(w).Encode(suite)
				default:
					t.Error(r.URL)
					http.NotFound(w, r)
				}
			})
			request := publishCheckRequest()
			if mode == "missing_token" {
				c.token = ""
			}
			if mode == "invalid_input" {
				request.Conclusion = "neutral"
			}
			result, err := c.PublishCheck(t.Context(), request)
			if err == nil {
				t.Fatal("unconfirmed write accepted", result)
			}
			var notSent *domain.RemoteCheckNotSent
			before := mode == "missing_token" || mode == "wrong_repository" || mode == "invalid_input"
			if errors.As(err, &notSent) != before {
				t.Fatal("wrong dispatch fact", err)
			}
			expected := int32(1)
			if before {
				expected = 0
			}
			if posts.Load() != expected {
				t.Fatal("write retried or bypassed preflight", posts.Load())
			}
			if !before && mode != "lost_response" && mode != "missing_id" && result.CheckID != 7 {
				t.Fatal("lost observed check identity", result)
			}
			if mode == "wrong_app" && (result.Observation == nil || result.Observation.AppID != 74) {
				t.Fatal("discarded actual provider source", result)
			}
		})
	}
}
