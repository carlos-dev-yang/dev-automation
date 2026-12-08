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

func draftFixture() domain.PRDraftRequest {
	return domain.PRDraftRequest{Lookup: lookupFixture(), HeadOID: testOID, Title: "Clarify skill boundary", Body: "Reviewed candidate and validation details."}
}
func TestCreateDraftChecksCandidateAndReconcilesLostResponseWithoutRepeatingWrite(t *testing.T) {
	var _ ports.PRDraftCreator = (*Client)(nil)
	for _, mode := range []string{"created", "already_exists", "head_changed_before", "head_changed_after", "repo_replaced", "unmarked_existing", "lookup_unavailable", "reply_lost", "missing_number", "no_credential"} {
		t.Run(mode, func(t *testing.T) {
			var posts, gets atomic.Int32
			var created atomic.Bool
			created.Store(mode == "already_exists" || mode == "unmarked_existing")
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					posts.Add(1)
					if r.URL.Path != "/repos/fixture/project/pulls" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "Bearer fixture-secret" {
						t.Error("incorrect write boundary")
					}
					var payload struct {
						Title, Body, Head, Base string
						Draft                   bool
						MaintainerCanModify     bool `json:"maintainer_can_modify"`
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Fatal(err)
					}
					expected := draftFixture()
					if payload.Title != expected.Title || payload.Body != expected.BodyWithMarker() || payload.Head != "codex/run-1" || payload.Base != "main" || !payload.Draft || payload.MaintainerCanModify {
						t.Errorf("write scope expanded: %+v", payload)
					}
					created.Store(true)
					w.WriteHeader(http.StatusCreated)
					if mode == "reply_lost" {
						w.Write([]byte(`{"id":`))
						return
					}
					p := listFixture(7, true)
					p["draft"] = true
					if mode == "missing_number" {
						p["number"] = 0
					}
					if mode == "head_changed_after" {
						p["head"].(map[string]any)["sha"] = resultOID
					}
					json.NewEncoder(w).Encode(p)
					return
				}
				gets.Add(1)
				switch r.URL.Path {
				case "/repos/fixture/project":
					id := 42
					if mode == "repo_replaced" {
						id = 43
					}
					json.NewEncoder(w).Encode(map[string]any{"id": id, "full_name": "fixture/project"})
				case "/repos/fixture/project/git/ref/heads/codex/run-1":
					oid := testOID
					if mode == "head_changed_before" {
						oid = resultOID
					}
					json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/codex/run-1", "object": map[string]any{"type": "commit", "sha": oid}})
				case "/repos/fixture/project/pulls":
					if mode == "lookup_unavailable" {
						w.WriteHeader(503)
						return
					}
					results := []map[string]any{}
					if created.Load() {
						results = append(results, listFixture(7, mode != "unmarked_existing"))
					}
					json.NewEncoder(w).Encode(results)
				case "/repos/fixture/project/pulls/7":
					json.NewEncoder(w).Encode(listFixture(7, true))
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					w.WriteHeader(404)
				}
			})
			if mode == "no_credential" {
				c.token = ""
			}
			result, err := c.CreateDraft(t.Context(), draftFixture())
			var notSent *domain.PRCreateNotSent
			switch mode {
			case "created":
				if err != nil || result.AlreadyExists || result.Observation.ID != "107" || !result.Observation.Draft || posts.Load() != 1 {
					t.Fatal(result, err, posts.Load())
				}
			case "already_exists":
				if err != nil || !result.AlreadyExists || result.Observation.ID != "107" || posts.Load() != 0 {
					t.Fatal(result, err, posts.Load())
				}
			case "reply_lost":
				if err == nil || errors.As(err, &notSent) || posts.Load() != 1 {
					t.Fatal("write loss became not-sent/success", result, err, posts.Load())
				}
				observed, readErr := c.FindPR(t.Context(), lookupFixture())
				if readErr != nil || observed == nil || observed.ID != "107" || posts.Load() != 1 {
					t.Fatal("lost write was repeated instead of read", observed, readErr, posts.Load())
				}
			case "missing_number":
				if err == nil || errors.As(err, &notSent) || result.Observation.ID != "" || posts.Load() != 1 {
					t.Fatal("incomplete response approved or marked unsent", result, err, posts.Load())
				}
			case "head_changed_after":
				if err == nil || errors.As(err, &notSent) || result.Observation.ID != "107" || result.Observation.HeadOID != resultOID || posts.Load() != 1 {
					t.Fatal("post-dispatch drift lost or approved", result, err, posts.Load())
				}
			default:
				if !errors.As(err, &notSent) || posts.Load() != 0 {
					t.Fatal("failed preflight wrote", result, err, posts.Load())
				}
			}
			if mode == "no_credential" && gets.Load() != 0 {
				t.Fatal("missing credential started preflight")
			}
		})
	}
}
func TestCreateDraftRejectsUnapprovedShapesBeforeNetwork(t *testing.T) {
	var calls atomic.Int32
	c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) })
	for _, mutate := range []func(*domain.PRDraftRequest){
		func(r *domain.PRDraftRequest) { r.HeadOID = "HEAD" }, func(r *domain.PRDraftRequest) { r.Lookup.BaseRef = r.Lookup.HeadRef() },
		func(r *domain.PRDraftRequest) { r.Title = "" }, func(r *domain.PRDraftRequest) { r.Body = strings.Repeat("x", 65537) },
		func(r *domain.PRDraftRequest) { r.Body = "pretend provenance\n<!-- rd-harness-run:other -->" },
	} {
		request := draftFixture()
		mutate(&request)
		if _, err := c.CreateDraft(t.Context(), request); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal(err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid request reached provider")
	}
}
