//go:build darwin

package checkrunner_test

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"

	"testing"
)

func TestActualCheckCannotPassAfterMutatingCandidate(t *testing.T) {
	for _, kind := range []string{"pass", "fail", "mutate", "missing_command"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			f := newOwnedFixture(t)
			manager, store := f.manager, f.store
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			runner, err := checkrunner.New(manager, f.source, store, map[string]checkrunner.Command{"fixture": {Executable: executable, Env: []string{"HARNESS_CHECK_HELPER=" + kind, "GORACE=atexit_sleep_ms=0"}}})
			if err != nil {
				t.Fatal(err)
			}
			spec := domain.CheckSpec{ID: "check", Version: "1", Command: "fixture", Args: []string{"-test.run=TestCheckHelper"}, TimeoutMillis: 1000, Required: true, DefinitionHash: "fixture-definition"}
			if kind == "missing_command" {
				spec.Command = "unregistered"
			}
			request := f.request()
			request.OperationKey = "check:one"
			request.Spec = spec
			result, err := runner.Execute(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			expected := map[string]domain.Verdict{"pass": domain.Pass, "fail": domain.Fail, "mutate": domain.Error, "missing_command": domain.Error}[kind]
			if result.Verdict != expected || result.SourceChanged != (kind == "mutate") {
				t.Fatalf("bad check result: %+v", result)
			}
			if err := store.Verify(ctx, result.Output); err != nil {
				t.Fatal(err)
			}
			if kind == "pass" {
				again, err := runner.Recover(ctx, request)
				if err != nil || again.Verdict != domain.Error {
					t.Fatalf("recovery treated interrupted check as fresh PASS: %+v %v", again, err)
				}
			}
		})
	}
}
func TestCheckHelper(t *testing.T) {
	kind := os.Getenv("HARNESS_CHECK_HELPER")
	if kind == "" {
		return
	}
	switch kind {
	case "large":
		if _, err := os.Stdout.Write(make([]byte, 800<<10)); err != nil {
			os.Exit(10)
		}
		os.Exit(0)
	case "pass":
		os.Exit(0)
	case "fail":
		os.Exit(7)
	case "mutate":
		if err := os.WriteFile("source.txt", []byte("changed by check"), 0600); err != nil {
			os.Exit(9)
		}
		os.Exit(0)
	}
	t.Fatal("unknown helper mode")
}
