package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

const testOID = "1111111111111111111111111111111111111111"
const resultOID = "2222222222222222222222222222222222222222"

func requestFixture() domain.PRReadRequest {
	return domain.PRReadRequest{Repository: domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}, Number: 7}
}
func responseFixture() map[string]any {
	repo := map[string]any{"id": 42, "full_name": "fixture/project"}
	return map[string]any{"id": 91, "number": 7, "state": "open", "draft": false, "merged": false, "merged_at": nil, "mergeable": true, "merge_commit_sha": resultOID,
		"head": map[string]any{"ref": "codex/run-1", "sha": testOID, "repo": repo},
		"base": map[string]any{"ref": "main", "sha": testOID, "repo": repo}}
}
func fixtureClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTLSServer(h)
	t.Cleanup(server.Close)
	c, err := New("fixture-secret")
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = server.URL
	c.http.Transport = server.Client().Transport
	t.Cleanup(func() { c.Close() })
	return c
}
func TestReadPRSeparatesTestMergeClosedAndActualMerge(t *testing.T) {
	var _ ports.PRReader = (*Client)(nil)
	for _, mode := range []string{"test_merge", "unknown_mergeability", "closed_unmerged", "merged", "deleted_head_repository", "fork_head"} {
		t.Run(mode, func(t *testing.T) {
			payload := responseFixture()
			switch mode {
			case "unknown_mergeability":
				payload["mergeable"] = nil
			case "closed_unmerged":
				payload["state"] = "closed"
			case "merged":
				payload["state"] = "closed"
				payload["merged"] = true
				payload["merged_at"] = "2026-12-08T00:00:00Z"
			case "fork_head":
				payload["head"].(map[string]any)["repo"] = map[string]any{"id": 43, "full_name": "fork/project"}
			case "deleted_head_repository":
				payload["head"].(map[string]any)["repo"] = nil
			}
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet || r.URL.RequestURI() != "/repos/fixture/project/pulls/7" || r.Header.Get("Authorization") != "Bearer fixture-secret" || r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" || r.Header.Get("Accept") != "application/vnd.github+json" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				json.NewEncoder(w).Encode(payload)
			})
			before := time.Now().UnixMilli()
			observation, err := c.ReadPR(t.Context(), requestFixture())
			if err != nil {
				t.Fatal(err)
			}
			if observation.Repository != requestFixture().Repository || observation.ID != "91" || observation.Number != 7 || observation.HeadOID != testOID || observation.HeadRef != "codex/run-1" || observation.BaseRef != "main" || observation.URL != "https://github.com/fixture/project/pull/7" || observation.ObservedAt < before || calls.Load() != 1 {
				t.Fatalf("bad binding: %+v calls=%d", observation, calls.Load())
			}
			if mode == "merged" {
				if observation.State != domain.PRMerged || observation.ResultingOID != resultOID || observation.MergedAt != 1796688000000 || observation.TestMergeOID != "" {
					t.Fatalf("lost actual merge: %+v", observation)
				}
			} else {
				if observation.ResultingOID != "" || observation.MergedAt != 0 || observation.State == domain.PRMerged {
					t.Fatalf("invented merge: %+v", observation)
				}
				if mode == "unknown_mergeability" && (observation.Mergeability != domain.PRMergeUnknown || observation.TestMergeOID != "") {
					t.Fatalf("unknown inferred: %+v", observation)
				}
				if mode == "test_merge" && (observation.TestMergeOID != resultOID || observation.Mergeability != domain.PRMergePossible) {
					t.Fatalf("lost test merge: %+v", observation)
				}
				if mode == "closed_unmerged" && observation.State != domain.PRClosed {
					t.Fatal(observation)
				}
			}
			if mode == "fork_head" && observation.HeadRepositoryID != "43" {
				t.Fatal("lost fork identity", observation)
			}
			if mode == "deleted_head_repository" && observation.HeadRepositoryID != "" {
				t.Fatal("invented deleted repository")
			}
		})
	}
}
func TestReadPRRejectsUnboundOrIncompleteProviderFacts(t *testing.T) {
	cases := map[string]func(map[string]any){
		"different_repository": func(p map[string]any) {
			p["base"].(map[string]any)["repo"] = map[string]any{"id": 43, "full_name": "fixture/project"}
		},
		"renamed_repository": func(p map[string]any) {
			p["base"].(map[string]any)["repo"] = map[string]any{"id": 42, "full_name": "other/project"}
		},
		"different_pr":        func(p map[string]any) { p["number"] = 8 },
		"missing_merged":      func(p map[string]any) { delete(p, "merged") },
		"missing_draft":       func(p map[string]any) { delete(p, "draft") },
		"merged_without_time": func(p map[string]any) { p["merged"] = true; p["state"] = "closed" },
		"merged_without_result": func(p map[string]any) {
			p["merged"] = true
			p["state"] = "closed"
			p["merged_at"] = "2026-12-08T00:00:00Z"
			p["merge_commit_sha"] = nil
		},
		"open_merged":        func(p map[string]any) { p["merged"] = true; p["merged_at"] = "2026-12-08T00:00:00Z" },
		"unmerged_with_time": func(p map[string]any) { p["merged_at"] = "2026-12-08T00:00:00Z" },
		"missing_head":       func(p map[string]any) { p["head"] = nil },
		"bad_oid":            func(p map[string]any) { p["base"].(map[string]any)["sha"] = "HEAD" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			payload := responseFixture()
			mutate(payload)
			c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(payload) })
			observation, err := c.ReadPR(t.Context(), requestFixture())
			if err == nil || observation.ID != "" {
				t.Fatalf("accepted uncertain observation: %+v %v", observation, err)
			}
		})
	}
}
func TestReadPRBoundsTransportAndDoesNotTurnInaccessibilityIntoAbsence(t *testing.T) {
	for _, code := range []int{401, 403, 404, 429, 500} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(code)
				w.Write([]byte("fixture-secret remote payload"))
			})
			observation, err := c.ReadPR(t.Context(), requestFixture())
			if !errors.Is(err, domain.ErrEvidenceUnavailable) || strings.Contains(err.Error(), "fixture-secret") || observation.ID != "" || calls.Load() != 1 {
				t.Fatalf("bad failure: %+v %v calls=%d", observation, err, calls.Load())
			}
		})
	}
	t.Run("redirect_denied", func(t *testing.T) {
		var leaked atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			leaked.Add(1)
			json.NewEncoder(w).Encode(responseFixture())
		}))
		defer target.Close()
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) })
		_, err := c.ReadPR(t.Context(), requestFixture())
		if err == nil || leaked.Load() != 0 {
			t.Fatalf("followed redirect: %v %d", err, leaked.Load())
		}
	})
	for _, mode := range []string{"oversized", "trailing_json", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "oversized":
					w.Write([]byte(strings.Repeat(" ", 3<<20)))
				case "trailing_json":
					json.NewEncoder(w).Encode(responseFixture())
					w.Write([]byte("{}"))
				case "cancelled":
					<-r.Context().Done()
				}
			})
			timeout := 2 * time.Second
			if mode == "cancelled" {
				timeout = 30 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			_, err := c.ReadPR(ctx, requestFixture())
			if err == nil {
				t.Fatal("accepted unbounded/incomplete read")
			}
			if mode == "cancelled" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
		})
	}
}
func TestReadPRRejectsUnregisteredTargetShapesBeforeHTTP(t *testing.T) {
	var calls atomic.Int32
	c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode(responseFixture())
	})
	for _, mutate := range []func(*domain.PRReadRequest){
		func(r *domain.PRReadRequest) { r.Repository.Host = "evil.example" }, func(r *domain.PRReadRequest) { r.Repository.ID = "" },
		func(r *domain.PRReadRequest) { r.Repository.Owner = "../fixture" }, func(r *domain.PRReadRequest) { r.Repository.Name = "project?token=secret" },
		func(r *domain.PRReadRequest) { r.Number = 0 }, func(r *domain.PRReadRequest) { r.Repository.Provider = "other" },
	} {
		request := requestFixture()
		mutate(&request)
		if _, err := c.ReadPR(t.Context(), request); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal(err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid target reached HTTP")
	}
	if _, err := New("token\nheader"); err == nil {
		t.Fatal("accepted credential control characters")
	}
}
