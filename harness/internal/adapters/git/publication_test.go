//go:build darwin

package git_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicationReadsOriginalCommitDespiteReplacementObjects(t *testing.T) {
	client, repo, _, _, command := syncFixture(t)
	oid := command("rev-parse", "HEAD")
	blob := command("rev-parse", "HEAD:source.txt")
	if err := os.WriteFile(filepath.Join(repo, "replacement.txt"), []byte("unreviewed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	replacement := command("hash-object", "-w", "replacement.txt")
	command("replace", blob, replacement)
	common := command("rev-parse", "--path-format=absolute", "--git-common-dir")
	files, err := client.ReadPublicationFiles(context.Background(), domain.Project{RepoPath: repo, CommonDir: common}, oid, "source.txt")
	if err != nil || len(files) != 1 || string(files[0].Data) != "initial\n" {
		t.Fatal("replace object changed published bytes", files, err)
	}
}

func TestFeedbackScope(t *testing.T) {
	c, repo, _, _, cmd := syncFixture(t)
	project := domain.Project{RepoPath: repo, CommonDir: cmd("rev-parse", "--path-format=absolute", "--git-common-dir"), StableRef: "refs/heads/" + cmd("branch", "--show-current")}
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("dirty"), 0600); err != nil {
		t.Fatal(err)
	}
	scope, err := c.ExploreGoal(t.Context(), project, `"initial" 문구를 수정해 줘`)
	if err != nil || scope.OID != cmd("rev-parse", "HEAD") || len(scope.Paths) != 1 || scope.Paths[0] != "source.txt" || scope.Design != "lean" || scope.Verification != "direct" {
		t.Fatal(scope, err)
	}
	risk := domain.AssessScope("완료 판정 한 줄 수정", scope.Paths)
	if risk.Design != "lean" || risk.Verification != "deep" || risk.Cost != "high" {
		t.Fatal(risk)
	}
	if unknown := domain.AssessScope("수정", nil); unknown.Uncertainty != "high" {
		t.Fatal(unknown)
	}
}
