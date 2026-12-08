package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestCommitSignalsReadExactCommitIncludingStatusCollisionAndEmptyTarget(t *testing.T) {
	var _ ports.CommitSignalsReader = (*Client)(nil)
	for _, mode := range []string{"checks_and_status", "statuses_only", "empty"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Error("observation made a write", r.Method)
				}
				switch r.URL.Path {
				case "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case "/repos/fixture/project/commits/" + testOID + "/status":
					page, _ := strconv.Atoi(r.URL.Query().Get("page"))
					if r.URL.Query().Get("per_page") != "100" || page < 1 || page > 2 {
						t.Error("unbounded status request", r.URL)
					}
					total := 101
					if mode == "empty" {
						total = 0
					}
					items := []any{}
					for i := (page - 1) * 100; i < min(page*100, total); i++ {
						name, state := fmt.Sprintf("ci-%d", i), "success"
						if i == 100 {
							name, state = "harness/acceptance", "failure"
						}
						items = append(items, map[string]any{"id": i + 1, "context": name, "state": state, "updated_at": "2026-12-08T00:00:00Z"})
					}
					json.NewEncoder(w).Encode(map[string]any{"sha": testOID, "repository": map[string]any{"id": 42, "full_name": "fixture/project"}, "total_count": total, "statuses": items})
				case "/repos/fixture/project/commits/" + testOID + "/check-runs":
					if r.URL.Query().Get("per_page") != "1" || r.URL.Query().Get("filter") != "latest" || r.URL.Query().Get("app_id") != "" || r.URL.Query().Get("check_name") != "" {
						t.Error("presence probe hid signals", r.URL)
					}
					items := []any{}
					if mode == "checks_and_status" {
						check, _ := checkFixture()
						items = append(items, check)
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "check_runs": items})
				default:
					t.Error("unexpected endpoint", r.URL)
					http.NotFound(w, r)
				}
			})
			o, err := c.ReadCommitSignals(t.Context(), domain.CommitSignalsRequest{Repository: requestFixture().Repository, OID: testOID})
			if err != nil || !o.Valid() || o.Repository != requestFixture().Repository || o.OID != testOID || o.HasChecks != (mode == "checks_and_status") {
				t.Fatal(o, err)
			}
			if mode == "empty" {
				if len(o.Statuses) != 0 || o.HasSignals() {
					t.Fatal("empty observation invented a required target", o)
				}
			} else if !o.HasSignals() || len(o.Statuses) != 101 || o.Statuses[100].Context != "harness/acceptance" || o.Statuses[100].State != "failure" {
				t.Fatal("same-name status lost behind successful checks", o)
			}
			if calls.Load() > 8 {
				t.Fatal("unbounded reads", calls.Load())
			}
		})
	}
}

func TestCommitSignalsNeverTreatPartialOrChangingFactsAsAbsence(t *testing.T) {
	for _, mode := range []string{"inaccessible", "wrong_repository", "wrong_commit", "missing_statuses", "missing_total", "partial", "duplicate_context", "case_alias", "duplicate_id", "too_many", "status_changed", "checks_appeared", "wrong_check_commit", "missing_checks"} {
		t.Run(mode, func(t *testing.T) {
			var calls, statusReads, checkReads atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path == "/repos/fixture/project" {
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
					return
				}
				if strings.HasSuffix(r.URL.Path, "/status") {
					n := statusReads.Add(1)
					if mode == "inaccessible" {
						http.Error(w, "secret provider response", http.StatusNotFound)
						return
					}
					item := map[string]any{"id": 1, "context": "ci", "state": "success", "updated_at": "2026-12-08T00:00:00Z"}
					p := map[string]any{"sha": testOID, "repository": map[string]any{"id": 42, "full_name": "fixture/project"}, "total_count": 1, "statuses": []any{item}}
					switch mode {
					case "wrong_repository":
						p["repository"] = map[string]any{"id": 43, "full_name": "fixture/project"}
					case "wrong_commit":
						p["sha"] = resultOID
					case "missing_statuses":
						p["statuses"], p["total_count"] = nil, 0
					case "missing_total":
						delete(p, "total_count")
					case "partial":
						p["total_count"] = 2
					case "too_many":
						p["total_count"] = 1001
					case "duplicate_context", "case_alias", "duplicate_id":
						other := map[string]any{"id": 2, "context": "ci", "state": "failure", "updated_at": "2026-12-08T00:00:00Z"}
						if mode == "case_alias" {
							other["context"] = "CI"
						}
						if mode == "duplicate_id" {
							other["id"], other["context"] = 1, "other"
						}
						p["statuses"], p["total_count"] = []any{item, other}, 2
					case "status_changed":
						if n > 1 {
							item["id"], item["state"] = 2, "failure"
						}
					}
					json.NewEncoder(w).Encode(p)
					return
				}
				if strings.HasSuffix(r.URL.Path, "/check-runs") {
					n := checkReads.Add(1)
					p := map[string]any{"total_count": 0, "check_runs": []any{}}
					if mode == "checks_appeared" && n > 1 || mode == "wrong_check_commit" {
						check, _ := checkFixture()
						if mode == "wrong_check_commit" {
							check["head_sha"] = resultOID
						}
						p["total_count"], p["check_runs"] = 1, []any{check}
					}
					if mode == "missing_checks" {
						delete(p, "check_runs")
					}
					json.NewEncoder(w).Encode(p)
					return
				}
				t.Error("unexpected endpoint", r.URL)
				http.NotFound(w, r)
			})
			r := domain.CommitSignalsRequest{Repository: requestFixture().Repository, OID: testOID}
			o, err := c.ReadCommitSignals(t.Context(), r)
			if err == nil || o.Valid() || strings.Contains(err.Error(), "secret") || calls.Load() > 6 {
				t.Fatal("uncertainty promoted or re-polled", o, err, calls.Load())
			}
			before := calls.Load()
			r.OID = "main"
			if _, err := c.ReadCommitSignals(t.Context(), r); err == nil || calls.Load() != before {
				t.Fatal("unfixed ref read", err)
			}
		})
	}
}
