//go:build darwin

package checkrunner_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestAdvisoryChecksDirtyWorkWithoutProducingCandidateEvidence(t *testing.T) {
	for _, mode := range []string{"pass", "fail"} {
		t.Run(mode, func(t *testing.T) {
			f := newOwnedFixture(t)
			ctx := context.Background()
			if err := os.WriteFile(filepath.Join(f.resource.Worktree.Path, "source.txt"), []byte("unfinished work"), 0600); err != nil {
				t.Fatal(err)
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			runner, err := checkrunner.New(f.manager, f.source, f.store, map[string]checkrunner.Command{"fixture": {Executable: exe, Env: []string{"HARNESS_CHECK_HELPER=" + mode, "GORACE=atexit_sleep_ms=0"}}})
			if err != nil {
				t.Fatal(err)
			}
			req := f.request()
			req.AdvisoryID = "advisory:fixture"
			req.OperationKey = string(req.AdvisoryID)
			req.Spec.Args = []string{"-test.run=^TestCheckHelper$"}
			capture, err := runner.DescribeCheckCapture(req)
			if err != nil || !capture.Valid() || capture.BatchID != "" || capture.AdvisoryID != req.AdvisoryID {
				t.Fatalf("capture: %+v %v", capture, err)
			}
			result, err := runner.Execute(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			want := domain.Pass
			if mode == "fail" {
				want = domain.Fail
			}
			if result.Verdict != want || !result.Advisory || result.Target.Valid() || result.ObservedSource == nil || !result.ObservedSource.Dirty || result.ObservedSource.Target.Commit.OID != f.resource.Worktree.BaseOID {
				t.Fatalf("advisory pretended to verify a candidate: %+v", result)
			}
			if err := f.store.Verify(ctx, result.Output); err != nil {
				t.Fatal(err)
			}
			batch := domain.EvaluationBatch{Checks: []domain.CheckSpec{req.Spec}, CheckResults: []domain.CheckResult{result}}
			if outcome, _ := batch.CheckOutcome(); outcome.Result == domain.Pass {
				t.Fatal("advisory output satisfied formal check")
			}
			resource := domain.Resource{ID: "check:" + req.OperationKey, OwnerRunID: "run", EffectID: req.AdvisoryID, Kind: "check_capture", Ownership: "exclusive", CleanupPhase: "post_run", State: "retiring", Check: &capture}
			cleanup := domain.RuntimeCleanup{Resource: resource, Check: &result, Output: result.Output}
			if err := runner.RemoveRuntime(ctx, cleanup); err != nil {
				t.Fatal(err)
			}
			if err := runner.ObserveRuntimeRemoved(ctx, cleanup); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(filepath.Join(f.resource.Worktree.Path, "source.txt"))
			if err != nil || string(body) != "unfinished work" {
				t.Fatalf("check/cleanup changed work: %q %v", body, err)
			}
		})
	}
}
