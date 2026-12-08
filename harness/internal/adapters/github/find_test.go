package github

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func lookupFixture() domain.PRLookupRequest {
	return domain.PRLookupRequest{Repository: requestFixture().Repository, RunID: "run-1", BaseRef: "main"}
}
func listFixture(number int, marked bool) map[string]any {
	p := responseFixture()
	p["id"] = number + 100
	p["number"] = number
	p["body"] = "unrelated description"
	if marked {
		p["body"] = "approved request\n\n" + lookupFixture().Marker()
	}
	return p
}
func TestFindPRReconcilesOneMarkerWithoutCreatingAnything(t *testing.T) {
	var _ ports.PRFinder = (*Client)(nil)
	for _, mode := range []string{"absent", "found", "closed", "later_page", "ambiguous", "unmarked", "changed_identity", "changed_marker", "unavailable", "limit"} {
		t.Run(mode, func(t *testing.T) {
			var lists, reads, writes atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					writes.Add(1)
					w.WriteHeader(500)
					return
				}
				switch r.URL.Path {
				case "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case "/repos/fixture/project/pulls":
					lists.Add(1)
					q := r.URL.Query()
					page, _ := strconv.Atoi(q.Get("page"))
					if q.Get("head") != "fixture:codex/run-1" || q.Get("base") != "main" || q.Get("state") != "all" || q.Get("per_page") != "100" || page < 1 {
						t.Errorf("unscoped lookup: %v", q)
					}
					if mode == "unavailable" {
						w.WriteHeader(503)
						return
					}
					result := []map[string]any{}
					switch mode {
					case "absent":
					case "ambiguous":
						result = []map[string]any{listFixture(7, true), listFixture(8, true)}
					case "unmarked":
						result = []map[string]any{listFixture(7, false)}
					case "later_page", "limit":
						if page == 1 || mode == "limit" {
							for i := range 100 {
								result = append(result, listFixture(page*100+i, false))
							}
						} else {
							result = append(result, listFixture(7, true))
						}
					default:
						result = []map[string]any{listFixture(7, true)}
					}
					json.NewEncoder(w).Encode(result)
				case "/repos/fixture/project/pulls/7":
					reads.Add(1)
					p := listFixture(7, true)
					if mode == "closed" {
						p["state"] = "closed"
					}
					if mode == "changed_identity" {
						p["id"] = 108
					}
					if mode == "changed_marker" {
						p["body"] = "removed during read"
					}
					json.NewEncoder(w).Encode(p)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL)
					w.WriteHeader(404)
				}
			})
			result, err := c.FindPR(t.Context(), lookupFixture())
			if writes.Load() != 0 {
				t.Fatal("recovery wrote to provider")
			}
			switch mode {
			case "absent":
				if err != nil || result != nil || reads.Load() != 0 {
					t.Fatal(result, err)
				}
			case "found", "closed", "later_page":
				if err != nil || result == nil || result.ID != "107" || result.Number != 7 || result.ResultingOID != "" || reads.Load() != 1 {
					t.Fatal(result, err)
				}
				if mode == "closed" && result.State != domain.PRClosed {
					t.Fatal("closed inferred merged", result)
				}
				if mode == "later_page" && lists.Load() != 2 {
					t.Fatal("ignored pagination", lists.Load())
				}
			default:
				if err == nil || result != nil {
					t.Fatalf("uncertainty became absence/success: %+v %v", result, err)
				}
			}
			if mode == "limit" && (lists.Load() != 10 || !errors.Is(err, domain.ErrEvidenceUnavailable)) {
				t.Fatal("unbounded/incomplete lookup", lists.Load(), err)
			}
		})
	}
}
func TestFindPRRejectsRepositoryReplacementBeforeListing(t *testing.T) {
	var lists atomic.Int32
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/fixture/project" {
			lists.Add(1)
		}
		json.NewEncoder(w).Encode(map[string]any{"id": 43, "full_name": "fixture/project"})
	})
	if result, err := c.FindPR(t.Context(), lookupFixture()); err == nil || result != nil || lists.Load() != 0 {
		t.Fatal("replacement repo searched", result, err, lists.Load())
	}
	bad := lookupFixture()
	bad.RunID = "../another"
	if _, err := c.FindPR(t.Context(), bad); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal(err)
	}
}
