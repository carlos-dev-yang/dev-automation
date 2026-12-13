//go:build darwin

package workspace_test

import (
	"context"
	"errors"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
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

type interruptedSource struct {
	preservation.Source
	inspected int
}

func (s *interruptedSource) Inspect(ctx context.Context, r domain.Resource) (gitadapter.Snapshot, error) {
	s.inspected++
	if s.inspected == 2 {
		return gitadapter.Snapshot{}, context.Canceled
	}
	return s.Source.Inspect(ctx, r)
}
func TestPreservationAfterInterruptedRestore(t *testing.T) {
	provider, git, repo := fixture(t)
	ctx := t.Context()
	r := resource(t, provider, git, repo, "interrupted-run")
	if _, err := provider.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "present"
	commitCleanupCandidate(t, r.Worktree.Path)
	tip, err := git.ResolveCommit(ctx, repo, r.Worktree.Branch)
	if err != nil {
		t.Fatal(err)
	}
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	root := t.TempDir()
	first, err := preservation.Open(root, git, &interruptedSource{Source: provider}, fs)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := first.DescribePreservation("preserve:interrupted", r)
	if err != nil {
		t.Fatal(err)
	}
	spec.OwnerToken = "original"
	req := domain.WorktreePreservation{Resource: r, Spec: spec, ExpectedTip: tip, RequiredObjects: []string{tip, r.Worktree.BaseOID}}
	if _, err = first.Preserve(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal("missing interruption", err)
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := preservation.Open(root, git, provider, fs)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if _, err = next.ObservePreserved(ctx, req); err == nil {
		t.Fatal("incomplete receipt accepted")
	}
	bundle := filepath.Join(spec.Path, "result.bundle")
	raw, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(bundle, raw[:len(raw)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = next.Preserve(ctx, req); err == nil {
		t.Fatal("trusted old restore despite corrupt bundle")
	}
	if err = os.WriteFile(bundle, raw, 0600); err != nil {
		t.Fatal(err)
	}
	result, err := next.Preserve(ctx, req)
	if err != nil {
		t.Fatal("clean recovery", err)
	}
	observed, err := next.ObservePreserved(ctx, req)
	if err != nil || result != observed || result.Bundle.Hash != domain.Digest(raw) {
		t.Fatal(observed, err)
	}
	got, err := git.ResolveCommit(ctx, repo, r.Worktree.Branch)
	if err != nil || got != tip {
		t.Fatal("candidate lost", got, err)
	}
}
