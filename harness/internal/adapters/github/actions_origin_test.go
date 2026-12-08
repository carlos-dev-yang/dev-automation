package github

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func actionsRunFixture() map[string]any {
	return map[string]any{"id": 41, "workflow_id": 31, "run_number": 5, "run_attempt": 2, "check_suite_id": 11, "head_sha": testOID, "event": "push", "repository": map[string]any{"id": 42, "full_name": "fixture/project"}, "head_repository": map[string]any{"id": 42, "full_name": "fixture/project"}}
}

func TestCurrentActionsCheckRequiresLatestWorkflowAndAttempt(t *testing.T) {
	for _, mode := range []string{"current_attempt", "new_workflow_without_named_check", "prior_attempt_job", "unrelated_trigger", "attempt_changed", "actions_permission_missing", "workflow_history_limit", "new_run_during_jobs", "job_missing"} {
		t.Run(mode, func(t *testing.T) {
			check, suite := checkFixture()
			check["app"], suite["app"] = map[string]any{"id": 73, "slug": "github-actions"}, map[string]any{"id": 73, "slug": "github-actions"}
			var actionCalls, details, histories atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Error("origin observation wrote", r.Method)
				}
				if strings.Contains(r.URL.Path, "/actions/") {
					actionCalls.Add(1)
					if mode == "actions_permission_missing" {
						http.Error(w, "forbidden", http.StatusForbidden)
						return
					}
				}
				run := actionsRunFixture()
				if mode == "unrelated_trigger" {
					run["event"] = "workflow_dispatch"
				}
				switch {
				case r.URL.Path == "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case strings.HasSuffix(r.URL.Path, "/commits/"+testOID+"/check-suites"):
					// The count is stable even though a newer suite has no named check.
					json.NewEncoder(w).Encode(map[string]any{"total_count": 2, "check_suites": []any{suite}})
				case strings.HasSuffix(r.URL.Path, "/commits/"+testOID+"/check-runs"):
					json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "check_runs": []any{check}})
				case strings.HasSuffix(r.URL.Path, "/check-runs/7"):
					json.NewEncoder(w).Encode(check)
				case strings.HasSuffix(r.URL.Path, "/check-suites/11"):
					json.NewEncoder(w).Encode(suite)
				case strings.HasSuffix(r.URL.Path, "/actions/runs"):
					if r.URL.Query().Get("check_suite_id") != "11" || r.URL.Query().Get("head_sha") != testOID {
						t.Error("origin query not bound", r.URL)
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "workflow_runs": []any{run}})
				case strings.HasSuffix(r.URL.Path, "/actions/workflows/31/runs"):
					n := histories.Add(1)
					if r.URL.Query().Get("head_sha") != testOID || r.URL.Query().Get("status") != "" || r.URL.Query().Get("event") != "" {
						t.Error("new executions filtered away", r.URL)
					}
					items := []any{run}
					if mode == "new_workflow_without_named_check" || mode == "new_run_during_jobs" && n == 2 {
						newer := actionsRunFixture()
						newer["id"], newer["run_number"], newer["check_suite_id"] = 42, 6, 12
						items = append(items, newer)
					}
					total := len(items)
					if mode == "workflow_history_limit" {
						total = 1000
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": total, "workflow_runs": items})
				case strings.HasSuffix(r.URL.Path, "/actions/runs/41"):
					if details.Add(1) > 1 && mode == "attempt_changed" {
						run["run_attempt"] = 3
					}
					json.NewEncoder(w).Encode(run)
				case strings.HasSuffix(r.URL.Path, "/actions/runs/41/attempts/2/jobs"):
					job := map[string]any{"id": 51, "run_id": 41, "head_sha": testOID, "name": "harness/acceptance", "status": "completed", "conclusion": "success", "check_run_url": "https://api.github.com/repos/fixture/project/check-runs/7"}
					if mode == "prior_attempt_job" {
						job["run_attempt"] = 1
					}
					jobs := []any{job}
					if mode == "job_missing" {
						jobs = []any{}
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": len(jobs), "jobs": jobs})
				default:
					t.Error("unexpected endpoint", r.URL)
					http.NotFound(w, r)
				}
			})
			o, err := c.ReadCurrentCheck(t.Context(), currentCheckRequest())
			if mode == "current_attempt" {
				if err != nil || o == nil || o.Workflow == nil || !o.Valid() || o.Workflow.RunID != 41 || o.Workflow.Attempt != 2 || o.Workflow.JobID != 51 || actionCalls.Load() == 0 {
					t.Fatal("current workflow/attempt not proven", o, err, actionCalls.Load())
				}
			} else if err == nil || o != nil {
				t.Fatal("unqualified Actions success selected", mode, o, err)
			}
			if actionCalls.Load() > 6 {
				t.Fatal("one-page source observation exceeded bounded reads", actionCalls.Load())
			}
		})
	}
}
