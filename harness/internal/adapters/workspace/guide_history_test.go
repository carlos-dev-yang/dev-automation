//go:build darwin

package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuideCheckpointHistory(t *testing.T) {
	p, g, repo := fixture(t)
	ctx := t.Context()
	r := resource(t, p, g, repo, "run-test")
	if _, err := p.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) string {
		cmd := exec.Command("/usr/bin/git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return string(b)
	}
	path := r.Worktree.Path
	file := filepath.Join(path, ".env")
	if e := os.WriteFile(file, []byte("only-dummy-data"), 0600); e != nil {
		t.Fatal(e)
	}
	git(path, "add", "-f", ".env")
	git(path, "commit", "-m", "first")
	git(path, "rm", ".env")
	git(path, "commit", "-m", "second")
	if e := os.WriteFile(filepath.Join(path, "source.txt"), []byte("new"), 0600); e != nil {
		t.Fatal(e)
	}
	original := strings.TrimSpace(git(path, "rev-parse", "HEAD"))
	if err := g.CheckCheckpoint(ctx, repo, r.Worktree.BaseOID, original, []string{"source.txt"}); err == nil {
		t.Fatal("legacy parent accepted")
	}
	r.State = "retiring"
	cp, e := p.Dispose(ctx, r, "archive", 1, []string{"source.txt"})
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(git(repo, "rev-list", "--objects", r.Worktree.BaseOID+".."+cp.OID), " .env") {
		t.Fatal("excluded .env still reachable in checkpoint history")
	}
}
