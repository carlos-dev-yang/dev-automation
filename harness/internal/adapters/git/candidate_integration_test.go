//go:build darwin

package git_test

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestCandidateIntegrationPinsObjectsWithoutChangingWorkingState(t *testing.T) {
	client, repo, manager := gitFixture(t)
	ctx := t.Context()
	git := func(args ...string) string {
		t.Helper()
		out, err := manager.Run(ctx, process.Spec{OperationKey: rand.Text(), Executable: "/usr/bin/git", Args: args, CWD: repo, Env: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, Timeout: 3 * time.Second, MaxOutputBytes: 65536})
		if err != nil || !out.ExitKnown || out.ExitCode != 0 {
			t.Fatal(out, err)
		}
		return strings.TrimSpace(string(out.Stdout))
	}
	base := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("candidate\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "source.txt")
	git("-c", "commit.gpgsign=false", "commit", "-m", "candidate")
	head := git("rev-parse", "HEAD")
	tree := git("rev-parse", "HEAD^{tree}")
	// HEAD can move and contain dirty user edits; only fixed commit objects count.
	git("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "later")
	later := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(repo, "untracked.txt"), []byte("keep\n"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := client.Snapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	project := domain.Project{ID: "p", RepoID: "r", Owner: "owner", RepoPath: snapshot.Path, CommonDir: snapshot.CommonDir, StableRef: "refs/heads/main"}
	worktrees := git("worktree", "list", "--porcelain")
	request := domain.CandidateIntegrationRequest{Project: project, HeadOID: head, BaseOID: base}
	result, err := client.InspectCandidateIntegration(ctx, request)
	if err != nil || !result.Valid() || result.ProjectID != "p" || result.RepoID != "r" || result.HeadOID != head || result.BaseOID != base || result.TargetOID != head || result.TreeOID != tree || result.Relation != "head_contains_base" {
		t.Fatal(result, err)
	}
	git("replace", head, base)
	replaced, err := client.InspectCandidateIntegration(ctx, request)
	if err != nil || replaced.TreeOID != tree || replaced.HeadOID != head {
		t.Fatal("replacement changed immutable object proof", replaced, err)
	}
	git("replace", "-d", head)
	graft := filepath.Join(snapshot.CommonDir, "info", "grafts")
	if err := os.WriteFile(graft, []byte(head+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if observed, err := client.InspectCandidateIntegration(ctx, request); err == nil || observed.Valid() {
		t.Fatal("legacy graft changed immutable proof", observed, err)
	}
	if err := os.Remove(graft); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"advanced_base", "missing_object", "dynamic_head", "foreign_repository"} {
		t.Run(scenario, func(t *testing.T) {
			bad := request
			switch scenario {
			case "advanced_base":
				bad.BaseOID = later
			case "missing_object":
				bad.BaseOID = strings.Repeat("a", 40)
			case "dynamic_head":
				bad.HeadOID = "HEAD"
			case "foreign_repository":
				bad.Project.CommonDir = filepath.Join(t.TempDir(), "foreign.git")
			}
			if observed, err := client.InspectCandidateIntegration(ctx, bad); err == nil || observed.Valid() {
				t.Fatal("unproved integration target", observed, err)
			}
		})
	}
	if git("rev-parse", "HEAD") != later || git("status", "--porcelain") != "?? untracked.txt" {
		t.Fatal("inspection changed work")
	}
	if got, err := os.ReadFile(filepath.Join(repo, "untracked.txt")); err != nil || string(got) != "keep\n" {
		t.Fatal(string(got), err)
	}
	if git("worktree", "list", "--porcelain") != worktrees {
		t.Fatal("inspection created another worktree")
	}
}
