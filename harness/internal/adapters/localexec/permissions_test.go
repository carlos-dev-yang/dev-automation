package localexec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestScopedWriterPermissions(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "0123456789abcdef0123456789abcdef"
	repo := filepath.Join(root, "repo")
	common := filepath.Join(repo, ".git")
	tree := filepath.Join(root, id)
	meta := filepath.Join(common, "worktrees", id)
	for _, dir := range []string{tree, meta, filepath.Join(common, "objects")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	spec := domain.WorktreeSpec{RepoPath: repo, CommonDir: common, Path: tree, BaseOID: strings.Repeat("a", 40), Branch: "refs/heads/codex/" + id, OwnerToken: "owner"}
	for name, value := range map[string]string{tree + "/.git": "gitdir: " + meta, meta + "/gitdir": tree + "/.git", meta + "/HEAD": "ref: " + spec.Branch} {
		if err := os.WriteFile(name, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := domain.StartRequest{Mutable: true, RunID: id, CWD: tree, Resource: &domain.Resource{Kind: "worktree", OwnerRunID: id, Ownership: "exclusive", Worktree: spec}}
	e := Executor{config: Config{IsolatedCommitRepo: repo}}
	args, err := e.sandboxArgs(r)
	got := strings.Join(args, " ")
	if err != nil || !strings.Contains(got, meta+"/index.lock") || !strings.Contains(got, common+"/"+spec.Branch+".lock") || strings.Contains(got, "danger-full-access") || strings.Contains(got, common+"/config") {
		t.Fatal(got, err)
	}
	r.Mutable = false
	if args, err = e.sandboxArgs(r); err != nil || strings.Join(args, " ") != "-s read-only" {
		t.Fatal(args, err)
	}
	r.Mutable = true
	e.config.IsolatedCommitRepo = ""
	if args, err = e.sandboxArgs(r); err != nil || strings.Join(args, " ") != "-s workspace-write" {
		t.Fatal(args, err)
	}
	e.config.IsolatedCommitRepo = repo
	r.Resource.OwnerRunID = "foreign"
	if _, err = e.sandboxArgs(r); err == nil {
		t.Fatal("wrong owner")
	}
	r.Resource.OwnerRunID = id
	if err = os.Symlink(root, common+"/refs"); err != nil {
		t.Fatal(err)
	}
	if _, err = e.sandboxArgs(r); err == nil {
		t.Fatal("symlinked refs")
	}
}
func TestManagedToolConsent(t *testing.T) {
	e := Executor{config: Config{ManagedMCP: true, ApproveGuideSubmit: true}}
	if err := e.BindMCP("http://127.0.0.1:12345/mcp"); err != nil {
		t.Fatal(err)
	}
	for _, required := range []bool{true, false} {
		args := strings.Join(e.arguments(domain.StartRequest{}, domain.RolePolicy{RequireMCP: required}, executionRecord{}, []string{"-s", "read-only"}), " ")
		if strings.Contains(args, `enabled_tools=["rd_guide","rd_read","rd_submit"]`) != required || (strings.Count(args, "approval_mode=") == 3) != required || strings.Contains(args, "rd_report.approval_mode") {
			t.Fatal(args)
		}
	}
}
