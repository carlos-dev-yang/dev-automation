//go:build darwin

package checkrunner_test

import (
	"context"
	"crypto/rand"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActualCheckCannotPassAfterMutatingCandidate(t *testing.T) {
	for _, kind := range []string{"pass", "fail", "mutate", "missing_command"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			manager, err := process.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer manager.Close()
			store, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			repo := t.TempDir()
			command := func(args ...string) {
				t.Helper()
				out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 1 << 20})
				if err != nil || out.ExitCode != 0 {
					t.Fatalf("fixture: %v %+v", err, out)
				}
			}
			command("init", "-b", "main")
			command("config", "user.name", "Fixture")
			command("config", "user.email", "fixture@example.invalid")
			if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("initial"), 0600); err != nil {
				t.Fatal(err)
			}
			command("add", "source.txt")
			command("-c", "commit.gpgsign=false", "commit", "-m", "initial")
			git, err := gitadapter.New("/usr/bin/git", manager)
			if err != nil {
				t.Fatal(err)
			}
			snap, err := git.Snapshot(ctx, repo)
			if err != nil {
				t.Fatal(err)
			}
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			runner, err := checkrunner.New(manager, git, store, map[string]checkrunner.Command{"fixture": {Executable: executable, Env: []string{"HARNESS_CHECK_HELPER=" + kind, "GORACE=atexit_sleep_ms=0"}}})
			if err != nil {
				t.Fatal(err)
			}
			spec := domain.CheckSpec{ID: "check", Version: "1", Command: "fixture", Args: []string{"-test.run=TestCheckHelper"}, TimeoutMillis: 1000, Required: true, DefinitionHash: "fixture-definition"}
			if kind == "missing_command" {
				spec.Command = "unregistered"
			}
			request := domain.CheckExecution{OperationKey: "check:one", CWD: repo, Spec: spec, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: snap.OID}}}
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
