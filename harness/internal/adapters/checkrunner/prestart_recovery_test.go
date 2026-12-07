//go:build darwin

package checkrunner_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type unavailableCheckSource struct{}

func (unavailableCheckSource) Inspect(context.Context, domain.Resource) (gitadapter.Snapshot, error) {
	return gitadapter.Snapshot{}, errors.New("temporary source inspection failure")
}

func TestCheckRecoveryDistinguishesUnstartedFromMissingMarker(t *testing.T) {
	f := newOwnedFixture(t)
	ctx := context.Background()
	runner, err := checkrunner.New(f.manager, f.source, f.store, map[string]checkrunner.Command{"fixture": {Executable: "/usr/bin/true"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, advisory := range []bool{false, true} {
		request := f.request()
		request.BatchID = "prestart"
		request.OperationKey = "prestart:test"
		if advisory {
			request.BatchID = ""
			request.AdvisoryID = "advisory:prestart"
			request.OperationKey = string(request.AdvisoryID)
		}
		// Equivalent to issued DB intent followed by a crash before process.Start.
		result, err := runner.Recover(ctx, request)
		if err != nil || result.Verdict != domain.Error || result.Advisory != advisory {
			t.Fatalf("unstarted effect never settled: %+v %v", result, err)
		}
		if err := f.store.Verify(ctx, result.Output); err != nil {
			t.Fatal(err)
		}
		capture, err := runner.DescribeCheckCapture(request)
		if err != nil {
			t.Fatal(err)
		}
		resource := domain.Resource{ID: "check:" + request.OperationKey, OwnerRunID: "run", EffectID: domain.EffectID(request.OperationKey), Kind: "check_capture", Ownership: "exclusive", CleanupPhase: "post_run", State: "retiring", Check: &capture}
		if err := runner.RemoveRuntime(ctx, domain.RuntimeCleanup{Resource: resource, Check: &result, Output: result.Output}); err != nil {
			t.Fatal(err)
		}
		// Directory absence cannot overrule an already observed spawn identity.
		request.PartialHandle = domain.ExecutionHandle{Adapter: "process", PID: 123, GroupID: 123, StartIdentity: "observed-birth"}
		if _, err := runner.Recover(ctx, request); err == nil {
			t.Fatal("capture absence concealed known spawn")
		}
	}
	request := f.request()
	request.OperationKey = "prestart:inspection"
	unavailable, err := checkrunner.New(f.manager, unavailableCheckSource{}, f.store, map[string]checkrunner.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unavailable.Execute(ctx, request); err == nil {
		t.Fatal("source failure hidden")
	}
	if result, err := runner.Recover(ctx, request); err != nil || result.Verdict != domain.Error {
		t.Fatal("pre-start I/O failure could not settle", result, err)
	}
	// An existing capture with a missing marker is damaged, not unstarted.
	request.OperationKey = "prestart:damaged"
	out, err := f.manager.Run(ctx, process.Spec{OperationKey: request.OperationKey, Executable: "/usr/bin/true", CWD: request.CWD, Timeout: time.Second, MaxOutputBytes: 1024})
	if err != nil || !out.ExitKnown {
		t.Fatal(out, err)
	}
	handle, err := f.manager.Lookup(ctx, request.OperationKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.processRoot, handle.ID, "state.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Recover(ctx, request); err == nil {
		t.Fatal("missing marker concealed damaged capture")
	}
	if _, err := os.Stat(filepath.Join(f.processRoot, handle.ID)); err != nil {
		t.Fatal("damaged capture was discarded", err)
	}
}
