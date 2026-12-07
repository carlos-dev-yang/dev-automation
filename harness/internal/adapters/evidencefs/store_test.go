package evidencefs_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// T10: evidence is content addressed, bounded and verified again at read time.
func TestFinalizeDeduplicatesAndDetectsMissingOrCorruptEvidence(t *testing.T) {
	root := t.TempDir()
	s, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	stage, err := s.Stage(ctx, bytes.NewBufferString("evidence"), 128)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.Finalize(ctx, stage)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Stage(ctx, bytes.NewBufferString("evidence"), 128)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := s.Finalize(ctx, other)
	if err != nil || duplicate != ref {
		t.Fatalf("dedup: %+v %v", duplicate, err)
	}
	data, err := s.Read(ctx, ref)
	if err != nil || string(data) != "evidence" {
		t.Fatalf("read: %q %v", data, err)
	}
	if err := os.WriteFile(filepath.Join(root, "objects", ref.Hash), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(ctx, ref); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatalf("corruption accepted: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "objects", ref.Hash)); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(ctx, ref); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatalf("missing accepted: %v", err)
	}
}

func TestRejectedStageLeavesNoPartialAndDoesNotEscapeRoot(t *testing.T) {
	root := t.TempDir()
	s, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if _, err := s.Stage(ctx, bytes.NewBufferString("too large"), 3); err == nil {
		t.Fatal("oversized evidence accepted")
	}
	entries, err := os.ReadDir(filepath.Join(root, "tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("partial files: %v %v", entries, err)
	}
	if _, err := s.Read(ctx, domain.ArtifactRef{ID: "../secret", Hash: "../secret", Size: 10}); err == nil {
		t.Fatal("untrusted path accepted")
	}
	stage, err := s.Stage(ctx, bytes.NewBufferString("pending"), 32)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tmp", stage.ID), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Finalize(ctx, stage); err == nil {
		t.Fatal("mutated stage finalized")
	}
}
