//go:build darwin

package git_test

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
)

func TestBundleRestoresExactCandidateAndBaseWithoutOriginalObjects(t *testing.T) {
	git, repo, manager := gitFixture(t)
	ctx := context.Background()
	base, err := git.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("result\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "source.txt"}, {"-c", "commit.gpgsign=false", "commit", "-m", "result"}} {
		out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", CWD: repo, Args: args, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: time.Second, MaxOutputBytes: 65536})
		if err != nil || out.ExitCode != 0 {
			t.Fatalf("fixture: %+v %v", out, err)
		}
	}
	tip, err := git.ResolveCommit(ctx, repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "result.bundle")
	if err := git.ExportBundle(ctx, "export", repo, "refs/heads/main", tip, bundle); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(t.TempDir(), "restored.git")
	if err := git.VerifyBundleRestore(ctx, "restore", bundle, "refs/heads/main", tip, []string{base, tip}, restored); err != nil {
		t.Fatal(err)
	}
	got, err := git.ResolveCommit(ctx, restored, "refs/heads/restored")
	if err != nil || got != tip {
		t.Fatalf("restoration not exact: %s %v", got, err)
	}
	if err := git.ExportBundle(ctx, "wrong-tip", repo, "refs/heads/main", base, filepath.Join(t.TempDir(), "wrong.bundle")); err == nil {
		t.Fatal("advanced ref archived as old candidate")
	}
	raw, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(t.TempDir(), "broken.bundle")
	if err := os.WriteFile(broken, raw[:len(raw)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if err := git.VerifyBundleRestore(ctx, "broken", broken, "refs/heads/main", tip, []string{base, tip}, filepath.Join(t.TempDir(), "broken.git")); err == nil {
		t.Fatal("truncated archive accepted for destructive cleanup")
	}
}
