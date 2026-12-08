package github

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func currentCheckRequest() domain.CurrentCheckRequest {
	return domain.CurrentCheckRequest{Repository: requestFixture().Repository, HeadOID: testOID, Check: domain.TrustedCheck{Name: "harness/acceptance", AppID: 73}}
}

func TestCurrentCheckSelectsRerunWithoutReusingHistoricalSuccess(t *testing.T) {
	var _ ports.CurrentCheckReader = (*Client)(nil)
	for _, mode := range []string{"successful_rerun", "failed_rerun", "queued_rerun", "hidden_active_rerun", "suite_rerequested", "absent"} {
		t.Run(mode, func(t *testing.T) {
			old, suite := checkFixture()
			current, _ := checkFixture()
			current["id"] = 8
			current["external_id"] = "new-execution"
			if mode == "successful_rerun" {
				old["conclusion"] = "failure"
			}
			if mode == "failed_rerun" {
				current["conclusion"], suite["conclusion"] = "failure", "failure"
			}
			if mode == "queued_rerun" || mode == "hidden_active_rerun" {
				current["status"], current["conclusion"], current["completed_at"] = "queued", nil, nil
			}
			if mode == "queued_rerun" || mode == "suite_rerequested" {
				suite["status"], suite["conclusion"] = "queued", nil
			}
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Error("selection wrote to provider", r.Method)
				}
				switch {
				case r.URL.Path == "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case strings.HasSuffix(r.URL.Path, "/check-suites"):
					json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "check_suites": []any{suite}})
				case strings.HasSuffix(r.URL.Path, "/check-runs"):
					q := r.URL.Query()
					if q.Get("app_id") != "73" || q.Get("check_name") != "harness/acceptance" || q.Get("status") != "" {
						t.Error("source or active checks filtered away", r.URL)
					}
					items := []any{current}
					if q.Get("filter") == "all" {
						items = []any{old, current}
					} else if q.Get("filter") != "latest" {
						t.Error("unknown selector", r.URL)
					} else if mode == "hidden_active_rerun" {
						items = []any{old}
					}
					if mode == "absent" {
						items = []any{}
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "check_runs": items})
				case strings.HasSuffix(r.URL.Path, "/check-runs/8"):
					json.NewEncoder(w).Encode(current)
				case strings.HasSuffix(r.URL.Path, "/check-suites/11"):
					json.NewEncoder(w).Encode(suite)
				default:
					t.Error("unexpected endpoint", r.URL)
					http.NotFound(w, r)
				}
			})
			o, err := c.ReadCurrentCheck(t.Context(), currentCheckRequest())
			switch mode {
			case "hidden_active_rerun":
				if err == nil || o != nil {
					t.Fatal("historical success hid an active rerun", o, err)
				}
			case "absent":
				if err != nil || o != nil {
					t.Fatal("missing required check became coverage", o, err)
				}
			default:
				if err != nil || o == nil || !o.Valid() || o.ID != 8 || o.ExternalID != "new-execution" {
					t.Fatal(o, err)
				}
				if mode == "failed_rerun" && o.Conclusion != "failure" || mode == "queued_rerun" && o.Status != "queued" || mode == "suite_rerequested" && o.SuiteStatus != "queued" {
					t.Fatal("current non-success promoted", o)
				}
			}
			if calls.Load() > 10 {
				t.Fatal("selection exceeded bounded reads", calls.Load())
			}
		})
	}
}

func TestCurrentCheckRejectsUnstableOrIncompleteSelection(t *testing.T) {
	for _, mode := range []string{"latest_changed", "active_appeared", "multiple_latest", "hidden_page", "wrong_app", "detail_changed", "suite_limit", "provider_failure"} {
		t.Run(mode, func(t *testing.T) {
			check, suite := checkFixture()
			var latest, lists, calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Error("unexpected write", r.Method)
				}
				switch {
				case r.URL.Path == "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case strings.HasSuffix(r.URL.Path, "/check-suites"):
					total := 1
					if mode == "suite_limit" {
						total = 1001
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": total, "check_suites": []any{suite}})
				case strings.HasSuffix(r.URL.Path, "/check-runs"):
					if mode == "provider_failure" {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					item, _ := checkFixture()
					total, items := 1, []any{item}
					if r.URL.Query().Get("filter") == "latest" {
						n := latest.Add(1)
						if mode == "latest_changed" && n == 2 {
							item["id"] = 9
						}
						if mode == "multiple_latest" {
							other, _ := checkFixture()
							other["id"] = 9
							total, items = 2, []any{item, other}
						}
					} else {
						n := lists.Add(1)
						if mode == "hidden_page" {
							total = 2
						}
						if mode == "active_appeared" && n == 2 {
							other, _ := checkFixture()
							other["id"], other["status"], other["conclusion"], other["completed_at"] = 9, "queued", nil, nil
							total, items = 2, []any{item, other}
						}
					}
					if mode == "wrong_app" {
						item["app"] = map[string]any{"id": 99}
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": total, "check_runs": items})
				case strings.HasSuffix(r.URL.Path, "/check-runs/7"):
					if mode == "detail_changed" {
						check["conclusion"] = "failure"
					}
					json.NewEncoder(w).Encode(check)
				case strings.HasSuffix(r.URL.Path, "/check-suites/11"):
					json.NewEncoder(w).Encode(suite)
				default:
					t.Error("unexpected endpoint", r.URL)
					http.NotFound(w, r)
				}
			})
			if o, err := c.ReadCurrentCheck(t.Context(), currentCheckRequest()); err == nil || o != nil {
				t.Fatal("incomplete observation became current check", o, err)
			}
			before := calls.Load()
			invalid := currentCheckRequest()
			invalid.HeadOID = "main"
			if o, err := c.ReadCurrentCheck(t.Context(), invalid); err == nil || o != nil || calls.Load() != before {
				t.Fatal("unfixed input queried provider", o, err)
			}
		})
	}
}
