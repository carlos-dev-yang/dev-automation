package github

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func branchRuleFixture(id int) map[string]any {
	return map[string]any{"type": "required_status_checks", "ruleset_source_type": "Repository", "ruleset_source": "fixture/project", "ruleset_id": id, "parameters": map[string]any{"strict_required_status_checks_policy": true, "required_status_checks": []any{map[string]any{"context": "harness/acceptance", "integration_id": 73}}}}
}

func TestBranchRulesPreserveAllApplicableSourcesAndUnknownRules(t *testing.T) {
	var _ ports.BranchRulesReader = (*Client)(nil)
	for _, empty := range []bool{false, true} {
		t.Run(strconv.FormatBool(empty), func(t *testing.T) {
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Errorf("unexpected write %s", r.Method)
				}
				if r.URL.Path == "/repos/fixture/project" {
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
					return
				}
				if r.URL.EscapedPath() != "/repos/fixture/project/rules/branches/release%2Fv1" || r.URL.Query().Get("per_page") != "100" {
					t.Errorf("wrong rules target %s", r.URL)
				}
				page := r.URL.Query().Get("page")
				rows := []any{}
				if !empty {
					switch page {
					case "1":
						for id := 1; id <= 100; id++ {
							rows = append(rows, branchRuleFixture(id))
						}
					case "2":
						rows = append(rows, map[string]any{"type": "future_rule", "ruleset_source_type": "Organization", "ruleset_source": "fixture", "ruleset_id": 101, "parameters": map[string]any{"future_requirement": true, "actor_id": int64(9007199254740993)}})
					default:
						t.Errorf("unbounded page %s", page)
					}
				}
				json.NewEncoder(w).Encode(rows)
			})
			o, err := c.ReadBranchRules(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "release/v1"})
			if err != nil || !o.Valid() || o.Scope != "active_rulesets" || o.Branch != "release/v1" {
				t.Fatal(o, err)
			}
			if empty {
				if o.Rules == nil || len(o.Rules) != 0 || calls.Load() != 3 {
					t.Fatal("absence not explicit", o, calls.Load())
				}
				return
			}
			if len(o.Rules) != 101 || calls.Load() != 4 {
				t.Fatal(len(o.Rules), calls.Load())
			}
			last := o.Rules[100]
			if last.Type != "future_rule" || last.SourceType != "Organization" || last.Source != "fixture" || last.RulesetID != 101 || !strings.Contains(string(last.Parameters), "9007199254740993") {
				t.Fatal("unknown requirement/source lost", last)
			}
		})
	}
}

func TestBranchRulesIncompleteOrInaccessibleIsNeverEmptyPolicy(t *testing.T) {
	for _, mode := range []string{"null", "duplicate_pages", "limit", "bad_source", "missing_identity", "bad_parameters", "forbidden", "not_found", "repository_changed"} {
		t.Run(mode, func(t *testing.T) {
			var calls, repoCalls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path == "/repos/fixture/project" {
					id := 42
					if repoCalls.Add(1) > 1 && mode == "repository_changed" {
						id = 43
					}
					json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": "fixture/project"})
					return
				}
				switch mode {
				case "null":
					w.Write([]byte("null"))
					return
				case "forbidden":
					http.Error(w, "fixture-secret", http.StatusForbidden)
					return
				case "not_found":
					http.Error(w, "fixture-secret", http.StatusNotFound)
					return
				}
				rows := []any{}
				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				if mode == "duplicate_pages" || mode == "limit" {
					for i := 1; i <= 100; i++ {
						id := i
						if mode == "limit" {
							id += (page - 1) * 100
						}
						rows = append(rows, branchRuleFixture(id))
					}
				} else {
					row := branchRuleFixture(1)
					switch mode {
					case "bad_source":
						row["ruleset_source"] = "different/project"
					case "missing_identity":
						delete(row, "ruleset_id")
					case "bad_parameters":
						row["parameters"] = []any{}
					}
					rows = append(rows, row)
				}
				json.NewEncoder(w).Encode(rows)
			})
			o, err := c.ReadBranchRules(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "main"})
			if !errors.Is(err, domain.ErrEvidenceUnavailable) || o.ObservedAt != 0 || o.Rules != nil || strings.Contains(err.Error(), "fixture-secret") || calls.Load() > 12 {
				t.Fatal(o, err, calls.Load())
			}
		})
	}
	var calls atomic.Int32
	c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) })
	if _, err := c.ReadBranchRules(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "main*"}); !errors.Is(err, domain.ErrInvalidRequest) || calls.Load() != 0 {
		t.Fatal(err, calls.Load())
	}
}
