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

func checkFixture() (map[string]any, map[string]any) {
	app := map[string]any{"id": 73, "slug": "fixture-app"}
	check := map[string]any{"id": 7, "name": "harness/acceptance", "head_sha": testOID, "status": "completed", "conclusion": "success", "completed_at": "2026-12-08T00:00:00Z", "external_id": "run:approval:contract", "check_suite": map[string]any{"id": 11}, "app": app}
	suite := map[string]any{"id": 11, "head_sha": testOID, "status": "completed", "conclusion": "success", "updated_at": "2026-12-08T00:00:01Z", "app": app, "repository": map[string]any{"id": 42, "full_name": "fixture/project"}}
	return check, suite
}
func TestReadCheckBindsCheckSuiteSourceAndPreservesNonSuccess(t *testing.T) {
	var _ ports.RemoteCheckReader = (*Client)(nil)
	for _, mode := range []string{"success", "neutral", "skipped", "queued", "suite_rerequested"} {
		t.Run(mode, func(t *testing.T) {
			check, suite := checkFixture()
			switch mode {
			case "neutral", "skipped":
				check["conclusion"] = mode
				suite["conclusion"] = mode
			case "queued":
				check["status"] = "queued"
				check["conclusion"] = nil
				check["completed_at"] = nil
				suite["status"] = "queued"
				suite["conclusion"] = nil
			case "suite_rerequested":
				suite["status"] = "queued"
				suite["conclusion"] = nil
			}
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Errorf("unexpected write %s", r.Method)
				}
				switch r.URL.RequestURI() {
				case "/repos/fixture/project/check-runs/7":
					json.NewEncoder(w).Encode(check)
				case "/repos/fixture/project/check-suites/11":
					json.NewEncoder(w).Encode(suite)
				default:
					t.Errorf("unexpected endpoint %s", r.URL)
					http.NotFound(w, r)
				}
			})
			r := domain.RemoteCheckRequest{Repository: requestFixture().Repository, ID: 7}
			o, err := c.ReadCheck(t.Context(), r)
			if err != nil || !o.Valid() || o.Repository != r.Repository || o.ID != 7 || o.SuiteID != 11 || o.AppID != 73 || o.HeadOID != testOID || o.Name != "harness/acceptance" || o.ExternalID != "run:approval:contract" || o.ObservedAt <= 0 || o.SuiteUpdatedAt != 1796688001000 || calls.Load() != 2 {
				t.Fatal(o, err, calls.Load())
			}
			if mode == "queued" {
				if o.Status != "queued" || o.Conclusion != "" || o.CompletedAt != 0 {
					t.Fatal(o)
				}
			} else {
				expected := mode
				if mode == "suite_rerequested" {
					expected = "success"
				}
				if o.Conclusion != expected || o.Status != "completed" || o.CompletedAt != 1796688000000 {
					t.Fatal(o)
				}
			}
			if mode == "suite_rerequested" && (o.SuiteStatus != "queued" || o.SuiteConclusion != "") {
				t.Fatal("suite re-request hidden behind old success", o)
			}
		})
	}
}
func TestReadCheckRejectsMissingIdentityAndInconsistentSuite(t *testing.T) {
	cases := map[string]func(map[string]any, map[string]any){
		"check id":                       func(c, s map[string]any) { c["id"] = 8 },
		"missing app":                    func(c, s map[string]any) { c["app"] = nil },
		"missing suite":                  func(c, s map[string]any) { c["check_suite"] = nil },
		"missing name":                   func(c, s map[string]any) { delete(c, "name") },
		"missing completed time":         func(c, s map[string]any) { c["completed_at"] = nil },
		"missing completed verdict":      func(c, s map[string]any) { c["conclusion"] = nil },
		"pending success":                func(c, s map[string]any) { c["status"] = "queued" },
		"unknown state":                  func(c, s map[string]any) { c["status"] = "approved" },
		"unknown conclusion":             func(c, s map[string]any) { c["conclusion"] = "passed" },
		"invalid oid":                    func(c, s map[string]any) { c["head_sha"] = "HEAD"; s["head_sha"] = "HEAD" },
		"suite id":                       func(c, s map[string]any) { s["id"] = 12 },
		"suite app":                      func(c, s map[string]any) { s["app"] = map[string]any{"id": 74} },
		"suite head":                     func(c, s map[string]any) { s["head_sha"] = resultOID },
		"suite repository":               func(c, s map[string]any) { s["repository"] = map[string]any{"id": 43, "full_name": "fixture/project"} },
		"suite renamed repository":       func(c, s map[string]any) { s["repository"] = map[string]any{"id": 42, "full_name": "other/project"} },
		"suite missing status":           func(c, s map[string]any) { delete(s, "status") },
		"suite missing verdict":          func(c, s map[string]any) { s["conclusion"] = nil },
		"suite missing observation time": func(c, s map[string]any) { delete(s, "updated_at") },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			check, suite := checkFixture()
			mutate(check, suite)
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "check-runs") {
					json.NewEncoder(w).Encode(check)
				} else {
					json.NewEncoder(w).Encode(suite)
				}
			})
			o, err := c.ReadCheck(t.Context(), domain.RemoteCheckRequest{Repository: requestFixture().Repository, ID: 7})
			if err == nil || o.ID != 0 {
				t.Fatal("unbound check accepted", o, err)
			}
		})
	}
}
func TestReadCheckCannotPromoteUnavailableSuiteOrInvalidRequest(t *testing.T) {
	for _, status := range []int{401, 404, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			check, _ := checkFixture()
			var calls atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if strings.Contains(r.URL.Path, "check-runs") {
					json.NewEncoder(w).Encode(check)
					return
				}
				w.WriteHeader(status)
				w.Write([]byte("fixture-secret"))
			})
			o, err := c.ReadCheck(t.Context(), domain.RemoteCheckRequest{Repository: requestFixture().Repository, ID: 7})
			if !errors.Is(err, domain.ErrEvidenceUnavailable) || o.ID != 0 || calls.Load() != 2 || strings.Contains(err.Error(), "fixture-secret") {
				t.Fatal(o, err, calls.Load())
			}
		})
	}
	var calls atomic.Int32
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "unexpected", 500) })
	if _, err := c.ReadCheck(t.Context(), domain.RemoteCheckRequest{Repository: requestFixture().Repository, ID: 0}); !errors.Is(err, domain.ErrInvalidRequest) || calls.Load() != 0 {
		t.Fatal(err, calls.Load())
	}
}
