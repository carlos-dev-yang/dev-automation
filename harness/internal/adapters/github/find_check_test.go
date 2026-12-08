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

func lookupCheckRequest() domain.RemoteCheckLookupRequest {
	r := publishCheckRequest()
	return domain.RemoteCheckLookupRequest{Repository: r.Repository, HeadOID: r.HeadOID, AppID: r.AppID, Name: r.Name, ExternalID: r.ExternalID}
}
func TestFindCheckRecoversLostWriteUsingBoundedIdentityLookup(t *testing.T) {
	var _ ports.RemoteCheckFinder = (*Client)(nil)
	for _, mode := range []string{"absent", "found", "paged", "lost_publish", "two_markers", "duplicate_id", "changed_detail", "scope_mismatch", "suite_limit", "suite_changed", "check_limit", "incomplete_page", "null_page", "provider_failure"} {
		t.Run(mode, func(t *testing.T) {
			check, suite := checkFixture()
			var posts, counts, lists atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					if mode != "lost_publish" || r.Method != http.MethodPost || r.URL.Path != "/repos/fixture/project/check-runs" {
						t.Error("unexpected write", r.Method, r.URL)
					}
					posts.Add(1)
					w.WriteHeader(http.StatusCreated)
					w.Write([]byte(`{"id":`))
					return
				}
				switch {
				case r.URL.Path == "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case r.URL.Path == "/repos/fixture/project/commits/"+testOID+"/check-suites":
					n := counts.Add(1)
					total := 1
					if mode == "suite_limit" {
						total = 1001
					}
					if mode == "suite_changed" && n == 2 {
						total = 2
					}
					if r.URL.Query().Get("app_id") != "" || r.URL.Query().Get("check_name") != "" || r.URL.Query().Get("per_page") != "1" {
						t.Error("suite cap filtered", r.URL)
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": total, "check_suites": []any{suite}})
				case r.URL.Path == "/repos/fixture/project/commits/"+testOID+"/check-runs":
					lists.Add(1)
					q := r.URL.Query()
					if q.Get("app_id") != "73" || q.Get("check_name") != "harness/acceptance" || q.Get("filter") != "all" || q.Get("per_page") != "100" {
						t.Error("unscoped lookup", r.URL)
					}
					if mode == "provider_failure" {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					items := []any{check}
					total := 1
					switch mode {
					case "absent":
						items = []any{}
						total = 0
					case "two_markers":
						other, _ := checkFixture()
						other["id"] = 8
						items = append(items, other)
						total = 2
					case "duplicate_id":
						items = append(items, check)
						total = 2
					case "scope_mismatch":
						other, _ := checkFixture()
						other["app"] = map[string]any{"id": 74}
						items = []any{other}
					case "check_limit":
						total = 1001
					case "incomplete_page":
						total = 2
					case "null_page":
						items = nil
					case "paged":
						total = 101
						if q.Get("page") == "1" {
							items = []any{}
							for i := range 100 {
								other, _ := checkFixture()
								other["id"] = 100 + i
								other["external_id"] = fmt.Sprintf("other-%d", i)
								items = append(items, other)
							}
						}
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": total, "check_runs": items})
				case strings.HasPrefix(r.URL.Path, "/repos/fixture/project/check-runs/"):
					if r.URL.Path != "/repos/fixture/project/check-runs/7" {
						t.Error("wrong detail", r.URL)
					}
					if mode == "changed_detail" {
						other, _ := checkFixture()
						other["external_id"] = "changed"
						json.NewEncoder(w).Encode(other)
					} else {
						json.NewEncoder(w).Encode(check)
					}
				case r.URL.Path == "/repos/fixture/project/check-suites/11":
					json.NewEncoder(w).Encode(suite)
				default:
					t.Error("unexpected endpoint", r.URL)
					http.NotFound(w, r)
				}
			})
			if mode == "lost_publish" {
				if _, err := c.PublishCheck(t.Context(), publishCheckRequest()); err == nil {
					t.Fatal("lost response not reported")
				}
			}
			got, err := c.FindCheck(t.Context(), lookupCheckRequest())
			switch mode {
			case "absent":
				if err != nil || got != nil {
					t.Fatal(got, err)
				}
			case "found", "paged", "lost_publish":
				if err != nil || got == nil || got.ID != 7 || got.ExternalID != "run:approval:contract" || got.AppID != 73 {
					t.Fatal(got, err)
				}
			default:
				if err == nil || got != nil {
					t.Fatal("uncertain lookup became result", got, err)
				}
			}
			expectedPosts := int32(0)
			if mode == "lost_publish" {
				expectedPosts = 1
			}
			if posts.Load() != expectedPosts || lists.Load() > 2 {
				t.Fatal("unexpected repeated work", posts.Load(), lists.Load())
			}
			if mode == "suite_limit" && lists.Load() != 0 {
				t.Fatal("queried truncated reference", lists.Load())
			}
		})
	}
}
func TestFindCheckStopsAtPageBudget(t *testing.T) {
	var pages atomic.Int32
	_, suite := checkFixture()
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/fixture/project":
			json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
		case strings.HasSuffix(r.URL.Path, "/check-suites"):
			json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "check_suites": []any{suite}})
		default:
			pages.Add(1)
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			items := []any{}
			for i := range 100 {
				check, _ := checkFixture()
				check["id"] = page*100 + i
				check["external_id"] = "other"
				items = append(items, check)
			}
			json.NewEncoder(w).Encode(map[string]any{"total_count": 1000, "check_runs": items})
		}
	})
	found, err := c.FindCheck(t.Context(), lookupCheckRequest())
	if err != nil || found != nil || pages.Load() != 10 {
		t.Fatal(found, err, pages.Load())
	}
}
