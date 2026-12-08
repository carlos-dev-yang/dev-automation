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

func TestPRCheckTargetSelectsObservedMergeSignalsWithoutAcceptingHeadSuccess(t *testing.T) {
	var _ ports.PRCheckTargetReader = (*Client)(nil)
	for _, mode := range []string{"head", "merge_checks", "merge_status", "merge_unavailable", "pr_changed", "merge_changed", "merge_unknown"} {
		t.Run(mode, func(t *testing.T) {
			var calls, prReads atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Error("target selection made a write", r.Method)
				}
				switch {
				case r.URL.Path == "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case r.URL.Path == "/repos/fixture/project/pulls/7":
					n := prReads.Add(1)
					p := responseFixture()
					if mode == "pr_changed" && n > 1 {
						p["head"].(map[string]any)["sha"] = resultOID
					}
					if mode == "merge_changed" && n > 1 {
						p["merge_commit_sha"] = strings.Repeat("3", 40)
					}
					if mode == "merge_unknown" {
						p["mergeable"] = nil
					}
					json.NewEncoder(w).Encode(p)
				case strings.HasSuffix(r.URL.Path, "/status"):
					oid := testOID
					merge := strings.Contains(r.URL.Path, resultOID)
					if merge {
						oid = resultOID
					}
					if merge && mode == "merge_unavailable" {
						http.NotFound(w, r)
						return
					}
					statuses := []any{}
					if merge && mode == "merge_status" {
						statuses = append(statuses, map[string]any{"id": 7, "context": "harness/acceptance", "state": "failure", "updated_at": "2026-12-08T00:00:00Z"})
					}
					json.NewEncoder(w).Encode(map[string]any{"sha": oid, "repository": map[string]any{"id": 42, "full_name": "fixture/project"}, "total_count": len(statuses), "statuses": statuses})
				case strings.HasSuffix(r.URL.Path, "/check-runs"):
					merge := strings.Contains(r.URL.Path, resultOID)
					checks := []any{}
					if !merge || mode == "merge_checks" {
						check, _ := checkFixture()
						if merge {
							check["head_sha"] = resultOID
						}
						checks = append(checks, check)
					}
					json.NewEncoder(w).Encode(map[string]any{"total_count": len(checks), "check_runs": checks})
				default:
					t.Error("unexpected endpoint", r.URL)
					http.NotFound(w, r)
				}
			})
			r := domain.PRCheckTargetRequest{PR: requestFixture(), HeadOID: testOID, BaseOID: testOID}
			o, err := c.ReadPRCheckTarget(t.Context(), r)
			valid := mode == "head" || mode == "merge_checks" || mode == "merge_status"
			if !valid {
				if err == nil || o.Valid() {
					t.Fatal("uncertain target fell back to head success", o, err)
				}
			} else {
				if err != nil || !o.Valid() || o.Request != r || o.Head.OID != testOID || o.TestMerge.OID != resultOID {
					t.Fatal(o, err)
				}
				want, kind := resultOID, "test_merge"
				if mode == "head" {
					want, kind = testOID, "head"
				}
				if o.TargetOID != want || o.TargetKind != kind || o.Selected().OID != want {
					t.Fatal("wrong check target", o)
				}
				if mode == "merge_status" && o.Selected().Statuses[0].State != "failure" {
					t.Fatal("lost conflicting status", o)
				}
				o.TargetOID = strings.Repeat("4", 40)
				if o.Valid() {
					t.Fatal("supplied target accepted without derivation")
				}
			}
			if calls.Load() > 14 {
				t.Fatal("observation re-polled", calls.Load())
			}
		})
	}
}
