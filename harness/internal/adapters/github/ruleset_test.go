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

func rulesetFixture() map[string]any {
	return map[string]any{"id": 51, "name": "Protected baseline", "target": "branch", "source_type": "Organization", "source": "fixture", "enforcement": "active", "bypass_actors": []any{}, "conditions": map[string]any{"ref_name": map[string]any{"include": []string{"refs/heads/release/*"}, "exclude": []string{}}}, "rules": []any{map[string]any{"type": "pull_request", "parameters": map[string]any{"required_approving_review_count": 1}}, map[string]any{"type": "future_rule", "parameters": map[string]any{"future_control": true}}}}
}
func TestRulesetReadPreservesHiddenEmptyAndPresentBypass(t *testing.T) {
	var _ ports.RulesetReader = (*Client)(nil)
	for _, mode := range []string{"hidden", "empty", "actors", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			dto := rulesetFixture()
			switch mode {
			case "hidden":
				delete(dto, "bypass_actors")
			case "actors":
				dto["bypass_actors"] = []any{map[string]any{"actor_type": "Team", "actor_id": 73, "bypass_mode": "pull_request"}, map[string]any{"actor_type": "DeployKey", "actor_id": nil, "bypass_mode": "always"}, map[string]any{"actor_type": "FutureActor", "actor_id": 74, "bypass_mode": "future_mode"}}
			case "disabled":
				dto["enforcement"] = "disabled"
			}
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Errorf("unexpected write %s", r.Method)
				}
				switch r.URL.RequestURI() {
				case "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case "/repos/fixture/project/rulesets/51?includes_parents=true":
					json.NewEncoder(w).Encode(dto)
				default:
					t.Errorf("unexpected request %s", r.URL)
					http.NotFound(w, r)
				}
			})
			o, err := c.ReadRuleset(t.Context(), domain.RulesetRequest{Repository: requestFixture().Repository, ID: 51})
			if err != nil || !o.Valid() || calls.Load() != 3 || o.ID != 51 || o.SourceType != "Organization" || o.Source != "fixture" || len(o.Rules) != 2 || o.Rules[1].Type != "future_rule" || !strings.Contains(string(o.Conditions), "refs/heads/release/*") {
				t.Fatal(o, err, calls.Load())
			}
			switch mode {
			case "hidden":
				if o.BypassActors != nil {
					t.Fatal("hidden actors defaulted to empty", o)
				}
			case "empty":
				if o.BypassActors == nil || len(o.BypassActors) != 0 {
					t.Fatal("explicit absence lost", o)
				}
			case "actors":
				if len(o.BypassActors) != 3 || o.BypassActors[0].ActorID == nil || *o.BypassActors[0].ActorID != 73 || o.BypassActors[1].ActorID != nil || o.BypassActors[2].ActorType != "FutureActor" || o.BypassActors[2].BypassMode != "future_mode" {
					t.Fatal(o.BypassActors)
				}
			case "disabled":
				if o.Enforcement != "disabled" {
					t.Fatal("disabled promoted to active", o)
				}
			}
		})
	}
}
func TestRulesetUnavailableOrWrongIdentityCannotProveNoBypass(t *testing.T) {
	for _, mode := range []string{"wrong_id", "wrong_source", "missing_rules", "missing_actor", "bad_conditions", "forbidden", "repository_changed"} {
		t.Run(mode, func(t *testing.T) {
			dto := rulesetFixture()
			switch mode {
			case "wrong_id":
				dto["id"] = 52
			case "wrong_source":
				dto["source"] = "another-organization"
			case "missing_rules":
				delete(dto, "rules")
			case "missing_actor":
				dto["bypass_actors"] = []any{map[string]any{"actor_type": "Team", "bypass_mode": "always"}}
			case "bad_conditions":
				dto["conditions"] = []any{}
			}
			var repoCalls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/fixture/project" {
					id := 42
					if repoCalls.Add(1) > 1 && mode == "repository_changed" {
						id = 43
					}
					json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": "fixture/project"})
					return
				}
				if mode == "forbidden" {
					http.Error(w, "fixture-secret", http.StatusForbidden)
					return
				}
				json.NewEncoder(w).Encode(dto)
			})
			o, err := c.ReadRuleset(t.Context(), domain.RulesetRequest{Repository: requestFixture().Repository, ID: 51})
			if !errors.Is(err, domain.ErrEvidenceUnavailable) || o.ObservedAt != 0 || o.BypassActors != nil || strings.Contains(err.Error(), "fixture-secret") {
				t.Fatal(o, err)
			}
		})
	}
}
