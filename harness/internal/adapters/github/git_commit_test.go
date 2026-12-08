package github

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestReadRemoteCommitPreservesExactTreeAndParentsWithoutMutation(t *testing.T) {
	var _ ports.RemoteCommitReader = (*Client)(nil)
	for _, parents := range [][]string{{strings.Repeat("b", 40), strings.Repeat("c", 40)}, {strings.Repeat("b", 40)}, {}} {
		var calls atomic.Int32
		oid, tree := strings.Repeat("a", 40), strings.Repeat("d", 40)
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if r.Method != http.MethodGet {
				t.Errorf("unexpected write %s", r.Method)
			}
			switch r.URL.Path {
			case "/repos/fixture/project":
				json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
			case "/repos/fixture/project/git/commits/" + oid:
				entries := []any{}
				for _, parent := range parents {
					entries = append(entries, map[string]any{"sha": parent})
				}
				json.NewEncoder(w).Encode(map[string]any{"sha": oid, "tree": map[string]any{"sha": tree}, "parents": entries})
			default:
				t.Errorf("wrong target %s", r.URL)
				http.NotFound(w, r)
			}
		})
		o, err := c.ReadCommit(t.Context(), domain.RemoteCommitRequest{Repository: requestFixture().Repository, OID: oid})
		if err != nil || !o.Valid() || o.OID != oid || o.TreeOID != tree || len(o.Parents) != len(parents) || calls.Load() != 3 {
			t.Fatal(o, err, calls.Load())
		}
		for i, parent := range parents {
			if o.Parents[i] != parent {
				t.Fatal("parent order lost", o)
			}
		}
	}
}
func TestReadRemoteCommitRejectsMissingOrWrongObjectEvidence(t *testing.T) {
	for _, mode := range []string{"wrong_oid", "missing_tree", "missing_parents", "duplicate_parents", "repository_changed", "inaccessible"} {
		t.Run(mode, func(t *testing.T) {
			oid := strings.Repeat("a", 40)
			dto := map[string]any{"sha": oid, "tree": map[string]any{"sha": strings.Repeat("d", 40)}, "parents": []any{map[string]any{"sha": strings.Repeat("b", 40)}}}
			switch mode {
			case "wrong_oid":
				dto["sha"] = strings.Repeat("e", 40)
			case "missing_tree":
				delete(dto, "tree")
			case "missing_parents":
				delete(dto, "parents")
			case "duplicate_parents":
				dto["parents"] = []any{map[string]any{"sha": strings.Repeat("b", 40)}, map[string]any{"sha": strings.Repeat("b", 40)}}
			}
			var repos atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/fixture/project" {
					id := 42
					if repos.Add(1) > 1 && mode == "repository_changed" {
						id = 43
					}
					json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": "fixture/project"})
					return
				}
				if mode == "inaccessible" {
					http.Error(w, "fixture-secret", http.StatusNotFound)
					return
				}
				json.NewEncoder(w).Encode(dto)
			})
			o, err := c.ReadCommit(t.Context(), domain.RemoteCommitRequest{Repository: requestFixture().Repository, OID: oid})
			if !errors.Is(err, domain.ErrEvidenceUnavailable) || o.ObservedAt != 0 || strings.Contains(err.Error(), "fixture-secret") {
				t.Fatal(o, err)
			}
		})
	}
}
