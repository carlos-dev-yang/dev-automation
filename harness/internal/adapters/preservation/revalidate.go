package preservation

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/ownedfs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
)

// A new bounded Preserve grant can verify the already exported bytes after
// the original fetch has stopped. Never execute Git in the old restore tree,
// promote an uncommitted exit marker or repeat the original export.
func (s *Store) revalidate(ctx context.Context, id string, rec *receipt) error {
	r := rec.Request
	dir, err := ownedfs.Inspect(s.root, id)
	if err != nil || rec.Removed || rec.Revalidated || dir != rec.Directory || dir.Inode == 0 {
		return domain.ErrConflict
	}
	if err = s.git.ConfirmRestoreExit(ctx, r.Spec.OperationKey+":restore"); err != nil {
		return err
	}
	if err = s.inspectSource(ctx, r); err != nil {
		return err
	}
	bundle, err := s.snapshotInterrupted(ctx, id)
	if err != nil {
		return err
	}
	if err = s.verifyFresh(ctx, r, bundle); err != nil {
		return err
	}
	if err = s.inspectSource(ctx, r); err != nil {
		return err
	}
	result, err := s.manifest(ctx, r, domain.PreservedResult{Bundle: bundle})
	if err != nil {
		return err
	}
	rec.Result = result
	rec.Revalidated = true
	return s.writeReceipt(id, *rec, false)
}
func (s *Store) snapshotInterrupted(ctx context.Context, id string) (domain.ArtifactRef, error) {
	name := id + "/result.bundle"
	info, err := s.root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return domain.ArtifactRef{}, domain.ErrConflict
	}
	file, err := s.root.Open(name)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	stage, err := s.evidence.Stage(ctx, file, domain.MaxArtifactBytes)
	if err = errors.Join(err, file.Close()); err != nil {
		return domain.ArtifactRef{}, err
	}
	return s.evidence.Finalize(ctx, stage)
}
func (s *Store) verifyFresh(ctx context.Context, r domain.WorktreePreservation, ref domain.ArtifactRef) error {
	raw, err := s.evidence.Read(ctx, ref)
	if err != nil {
		return err
	}
	name := "verify-" + rand.Text()
	if err = s.root.Mkdir(name, 0700); err != nil {
		return err
	}
	dir, err := ownedfs.Inspect(s.root, name)
	if err != nil {
		return err
	}
	path := filepath.Join(s.path, name)
	bundle := filepath.Join(path, "result.bundle")
	f, err := s.root.OpenFile(name+"/result.bundle", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	// Keep scratch on an uncertain command outcome.
	if err = s.git.VerifyBundleRestore(ctx, name, bundle, r.Resource.Worktree.Branch, r.ExpectedTip, r.RequiredObjects, filepath.Join(path, "restore.git")); err != nil {
		return err
	}
	if current, e := ownedfs.Inspect(s.root, name); e != nil || current != dir {
		return domain.ErrConflict
	}
	return s.root.RemoveAll(name)
}

// The previous restore has no durable ownership receipt for its children.
// Retain the entire original directory instead of authorizing recursive removal.
func (s *Store) retainInterrupted(id string, rec *receipt) error {
	target := "retired/" + id + ".interrupted"
	dir, err := ownedfs.Inspect(s.root, id)
	if err == nil {
		if rec.Removed || dir != rec.Directory {
			return domain.ErrConflict
		}
		if _, e := s.root.Lstat(target); !errors.Is(e, os.ErrNotExist) {
			return domain.ErrConflict
		}
		if err = s.root.Rename(id, target); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	current, err := ownedfs.Inspect(s.root, target)
	if err != nil || current != rec.Directory {
		return domain.ErrConflict
	}
	rec.Removed = true
	return s.writeReceipt(id, *rec, false)
}
