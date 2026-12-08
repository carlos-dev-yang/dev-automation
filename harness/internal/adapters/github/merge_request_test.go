package github

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestMergeRequestUsesExactHeadWithoutBypassOrRetry(t *testing.T) {
	for _, status := range []int{http.StatusAccepted, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			writes := 0
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/repos/fixture/project" {
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
					return
				}
				if r.Method != http.MethodPut || r.URL.Path != "/repos/fixture/project/pulls/7/merge-async" {
					t.Error("unexpected request", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				writes++
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["sha"] != testOID || body["merge_method"] != "merge" || body["merge_action"] != "direct_merge" || body["bypass_rules"] != false || len(body) != 4 {
					t.Error("unapproved merge payload", body)
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]any{"status": "pending"})
			})
			err := c.RequestMerge(t.Context(), domain.PRMergeRequest{PR: domain.PRReadRequest{Repository: requestFixture().Repository, Number: 7}, HeadOID: testOID, Method: "merge"})
			if (status == http.StatusAccepted) != (err == nil) || writes != 1 {
				t.Fatal(err, writes)
			}
		})
	}
}
