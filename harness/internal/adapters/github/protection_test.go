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

func protectionFixture() map[string]any {
	return map[string]any{
		"url":                "https://api.github.com/repos/fixture/project/branches/release/v1/protection",
		"enforce_admins":     map[string]any{"enabled": true},
		"allow_force_pushes": map[string]any{"enabled": false}, "allow_deletions": map[string]any{"enabled": false},
		"required_status_checks":        map[string]any{"strict": true, "contexts": []string{"harness/acceptance"}, "checks": []any{map[string]any{"context": "harness/acceptance", "app_id": 73}}},
		"required_pull_request_reviews": map[string]any{"dismiss_stale_reviews": true, "required_approving_review_count": 1, "require_code_owner_reviews": false, "require_last_push_approval": true, "bypass_pull_request_allowances": map[string]any{"users": []any{}, "teams": []any{}, "apps": []any{}}},
	}
}

func TestClassicRequiredChecksDistinguishesExplicitNullFromMissing(t *testing.T) {
	for _, mode := range []string{"explicit_null", "missing", "configured"} {
		t.Run(mode, func(t *testing.T) {
			body := protectionFixture()
			switch mode {
			case "explicit_null":
				body["required_status_checks"] = nil
			case "missing":
				delete(body, "required_status_checks")
			}
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/fixture/project" {
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
					return
				}
				json.NewEncoder(w).Encode(body)
			})
			o, err := c.ReadBranchProtection(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "release/v1"})
			if err != nil || !o.Valid() || o.ChecksAbsent != (mode == "explicit_null") || (o.Checks != nil) != (mode == "configured") {
				t.Fatal(o, err)
			}
		})
	}
}
func TestReadClassicProtectionPreservesKnownUnknownAndBypass(t *testing.T) {
	var _ ports.BranchProtectionReader = (*Client)(nil)
	for _, mode := range []string{"configured", "missing_optional", "any_app", "bypass"} {
		t.Run(mode, func(t *testing.T) {
			body := protectionFixture()
			switch mode {
			case "missing_optional":
				delete(body, "allow_force_pushes")
				delete(body["required_status_checks"].(map[string]any), "strict")
				delete(body["required_status_checks"].(map[string]any), "checks")
				delete(body["required_pull_request_reviews"].(map[string]any), "bypass_pull_request_allowances")
			case "any_app":
				body["required_status_checks"].(map[string]any)["checks"].([]any)[0].(map[string]any)["app_id"] = -1
			case "bypass":
				body["enforce_admins"].(map[string]any)["enabled"] = false
				body["required_pull_request_reviews"].(map[string]any)["bypass_pull_request_allowances"].(map[string]any)["apps"] = []any{map[string]any{"id": 74}}
			}
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Errorf("unexpected mutation %s", r.Method)
				}
				switch r.URL.RequestURI() {
				case "/repos/fixture/project":
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
				case "/repos/fixture/project/branches/release%2Fv1/protection":
					json.NewEncoder(w).Encode(body)
				default:
					t.Errorf("unexpected request %s", r.URL)
					http.NotFound(w, r)
				}
			})
			o, err := c.ReadBranchProtection(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "release/v1"})
			if err != nil || !o.Valid() || o.Repository.ID != "42" || o.Branch != "release/v1" || o.Scope != "classic" || o.ObservedAt <= 0 || calls.Load() != 3 || o.Checks == nil || o.Reviews == nil {
				t.Fatal(o, err, calls.Load())
			}
			switch mode {
			case "missing_optional":
				if o.AllowForcePushes != nil || o.Checks.Strict != nil || o.Checks.Checks != nil || o.Reviews.Bypass != nil {
					t.Fatal("invented missing facts", o)
				}
			case "any_app":
				if o.Checks.Checks[0].AppID == nil || *o.Checks.Checks[0].AppID != -1 {
					t.Fatal("any-app restriction promoted", o.Checks)
				}
			case "bypass":
				if o.EnforceAdmins == nil || *o.EnforceAdmins || o.Reviews.Bypass == nil || len(o.Reviews.Bypass.Apps) != 1 || o.Reviews.Bypass.Apps[0] != 74 {
					t.Fatal("bypass hidden", o)
				}
			default:
				if o.EnforceAdmins == nil || !*o.EnforceAdmins || o.AllowForcePushes == nil || *o.AllowForcePushes || o.Checks.Checks[0].Context != "harness/acceptance" || *o.Checks.Checks[0].AppID != 73 || o.Reviews.Bypass == nil || o.Reviews.Bypass.Apps == nil {
					t.Fatal("lost known values", o)
				}
			}
		})
	}
}
func TestReadClassicProtectionRejectsIdentityChangesAndMalformedFacts(t *testing.T) {
	for _, mode := range []string{"wrong_repo_before", "wrong_repo_after", "wrong_branch", "missing_url", "invalid_app", "duplicate_check", "invalid_bypass_id", "invalid_review_count"} {
		t.Run(mode, func(t *testing.T) {
			body := protectionFixture()
			var repos atomic.Int32
			var reads atomic.Int32
			switch mode {
			case "wrong_branch":
				body["url"] = "https://api.github.com/repos/fixture/project/branches/main/protection"
			case "missing_url":
				delete(body, "url")
			case "invalid_app":
				body["required_status_checks"].(map[string]any)["checks"].([]any)[0].(map[string]any)["app_id"] = 0
			case "duplicate_check":
				checks := body["required_status_checks"].(map[string]any)
				checks["checks"] = append(checks["checks"].([]any), checks["checks"].([]any)[0])
			case "invalid_bypass_id":
				body["required_pull_request_reviews"].(map[string]any)["bypass_pull_request_allowances"].(map[string]any)["users"] = []any{map[string]any{"id": 0}}
			case "invalid_review_count":
				body["required_pull_request_reviews"].(map[string]any)["required_approving_review_count"] = -1
			}
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/fixture/project" {
					n := repos.Add(1)
					id := 42
					if mode == "wrong_repo_before" || mode == "wrong_repo_after" && n == 2 {
						id = 43
					}
					json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": "fixture/project"})
					return
				}
				reads.Add(1)
				json.NewEncoder(w).Encode(body)
			})
			o, err := c.ReadBranchProtection(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "release/v1"})
			if err == nil || o.ObservedAt != 0 {
				t.Fatal("accepted uncertain protection", o, err)
			}
			if mode == "wrong_repo_before" && reads.Load() != 0 {
				t.Fatal("wrong repository reached policy", reads.Load())
			}
		})
	}
}
func TestReadClassicProtectionDoesNotInferAbsenceFromInaccessibility(t *testing.T) {
	for _, status := range []int{403, 404, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path == "/repos/fixture/project" {
					json.NewEncoder(w).Encode(map[string]any{"id": 42, "full_name": "fixture/project"})
					return
				}
				w.WriteHeader(status)
				w.Write([]byte("fixture-secret"))
			})
			o, err := c.ReadBranchProtection(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: "release/v1"})
			if !errors.Is(err, domain.ErrEvidenceUnavailable) || o.ObservedAt != 0 || calls.Load() != 2 || strings.Contains(err.Error(), "fixture-secret") {
				t.Fatal(o, err, calls.Load())
			}
		})
	}
	var calls atomic.Int32
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "unexpected", 500) })
	for _, branch := range []string{"../main", "main?unsafe", "main*", ""} {
		if _, err := c.ReadBranchProtection(t.Context(), domain.BranchProtectionRequest{Repository: requestFixture().Repository, Branch: branch}); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal(err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal(calls.Load())
	}
}
