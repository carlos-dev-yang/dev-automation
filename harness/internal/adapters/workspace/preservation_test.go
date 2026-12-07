//go:build darwin

package workspace_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/preservation"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestResultPreservationOwnsScratchAndPersistsRestorableBundle(t *testing.T) {
	workspace, git, repo := fixture(t)
	ctx := context.Background()
	r := resource(t, workspace, git, repo, "preserve-run")
	if _, err := workspace.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "present"
	evidence, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer evidence.Close()
	archive, err := preservation.Open(t.TempDir(), git, workspace, evidence)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	spec, err := archive.DescribePreservation("preserve:run", r)
	if err != nil {
		t.Fatal(err)
	}
	spec.OwnerToken = "owned-archive"
	request := domain.WorktreePreservation{Resource: r, Spec: spec, ExpectedTip: r.Worktree.BaseOID, RequiredObjects: []string{r.Worktree.BaseOID}}
	if err := os.WriteFile(filepath.Join(r.Worktree.Path, "user.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Preserve(ctx, request); err == nil {
		t.Fatal("dirty tree archived for deletion")
	}
	if _, err := os.Stat(spec.Path); !os.IsNotExist(err) {
		t.Fatalf("unsafe source created scratch: %v", err)
	}
	if err := os.Remove(filepath.Join(r.Worktree.Path, "user.txt")); err != nil {
		t.Fatal(err)
	}
	result, err := archive.Preserve(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if err := evidence.Verify(ctx, result.Bundle); err != nil {
		t.Fatal(err)
	}
	raw, err := evidence.Read(ctx, result.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var manifest domain.GitArchiveManifest
	if err := domain.DecodeStrict(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ExpectedTip != request.ExpectedTip || manifest.Bundle != result.Bundle || manifest.ResourceID != r.ID {
		t.Fatalf("unbound proof: %+v", manifest)
	}
	if _, err := os.Stat(spec.Path); !os.IsNotExist(err) {
		t.Fatalf("verification scratch remains: %v", err)
	}
	// Restore independently again from the content-addressed bytes, not the original temporary bundle.
	raw, err = evidence.Read(ctx, result.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "result.bundle")
	if err := os.WriteFile(bundle, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := git.VerifyBundleRestore(ctx, "independent-consumer", bundle, r.Worktree.Branch, request.ExpectedTip, request.RequiredObjects, filepath.Join(t.TempDir(), "restore.git")); err != nil {
		t.Fatal(err)
	}
	again, err := archive.Preserve(ctx, request)
	if err != nil || again != result {
		t.Fatalf("archive duplicated: %+v %v", again, err)
	}
	wrong := request
	wrong.Spec.OwnerToken = "foreign"
	if _, err := archive.Preserve(ctx, wrong); err == nil {
		t.Fatal("foreign archive receipt adopted")
	}
	if err := os.Mkdir(spec.Path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spec.Path, "new-data"), []byte("new owner"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Preserve(ctx, request); err == nil {
		t.Fatal("reused scratch removed")
	}
	if _, err := os.Stat(filepath.Join(spec.Path, "new-data")); err != nil {
		t.Fatal("foreign data lost")
	}
}
