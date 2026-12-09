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
