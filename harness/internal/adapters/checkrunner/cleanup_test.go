//go:build darwin

package checkrunner_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"testing"
)

func TestCheckCaptureCleanupRequiresDurableEvidenceAndRecoversWithoutRespawn(t *testing.T) {
	f := newOwnedFixture(t)
	ctx := context.Background()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runner, err := checkrunner.New(f.manager, f.source, f.store, map[string]checkrunner.Command{"fixture": {Executable: binary, Env: []string{"HARNESS_CHECK_HELPER=large", "GORACE=atexit_sleep_ms=0"}}})
	if err != nil {
		t.Fatal(err)
	}
	request := f.request()
	request.BatchID = "batch"
	request.Spec.Args = []string{"-test.run=^TestCheckHelper$"}
	request.Spec.TimeoutMillis = 10000
	request.OperationKey = "batch:test"
	result, err := runner.Execute(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output.Size <= 1<<20 || result.Verdict != domain.Pass {
		t.Fatal("large successful capture not reproduced", result)
	}
	spec, err := runner.DescribeCheckCapture(request)
	if err != nil {
		t.Fatal(err)
	}
	resource := domain.Resource{ID: "check:" + request.OperationKey, OwnerRunID: "run", EffectID: domain.EffectID(request.OperationKey), Kind: "check_capture", Ownership: "exclusive", CleanupPhase: "post_run", State: "retiring", Check: &spec}
	cleanup := domain.RuntimeCleanup{Resource: resource, Check: &result, Output: result.Output}
	bad := cleanup
	bad.Output.Hash = "changed"
	if err := runner.RemoveRuntime(ctx, bad); err == nil {
		t.Fatal("unverified evidence authorized deletion")
	}
	if _, err := f.manager.Lookup(ctx, request.OperationKey); err != nil {
		t.Fatal("capture deleted before evidence verified", err)
	}
	if err := runner.RemoveRuntime(ctx, cleanup); err != nil {
		t.Fatal(err)
	}
	if _, err := f.manager.Lookup(ctx, request.OperationKey); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("check capture remained", err)
	}
	if err := runner.ObserveRuntimeRemoved(ctx, cleanup); err != nil {
		t.Fatal("crash after deletion cannot reconcile", err)
	}
	if err := runner.RemoveRuntime(ctx, cleanup); err != nil {
		t.Fatal("cleanup repeated unsafely", err)
	}
	if err := f.store.Verify(ctx, result.Output); err != nil {
		t.Fatal("durable evidence lost", err)
	}
}
