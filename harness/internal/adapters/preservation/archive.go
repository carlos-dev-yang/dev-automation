// Package preservation creates independently restored Git bundles before a
// workspace may be discarded. Its private scratch is never an AI working path.
package preservation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/ownedfs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type Source interface {
	Inspect(context.Context, domain.Resource) (gitadapter.Snapshot, error)
}
type Store struct {
	root     *os.Root
	path     string
	git      *gitadapter.Client
	source   Source
	evidence ports.EvidenceStore
}
type receipt struct {
	Revalidated      bool                        `json:"revalidated,omitempty"`
	Request          domain.WorktreePreservation `json:"request"`
	Directory        ownedfs.Identity            `json:"directory"`
	RestoreDirectory ownedfs.Identity            `json:"restore_directory"`
	Result           domain.PreservedResult      `json:"result"`
	Removed          bool                        `json:"removed"`
}

func Open(path string, git *gitadapter.Client, source Source, evidence ports.EvidenceStore) (*Store, error) {
	if !filepath.IsAbs(path) || git == nil || source == nil || evidence == nil {
		return nil, domain.ErrInvalidRequest
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(canonical)
	if err != nil {
		return nil, err
	}
	if err := root.MkdirAll("retired", 0700); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return &Store{root: root, path: canonical, git: git, source: source, evidence: evidence}, nil
}
func (s *Store) Close() error { return s.root.Close() }
func operationID(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])
}
func (s *Store) DescribePreservation(key string, r domain.Resource) (domain.PreservationSpec, error) {
	if key == "" || len(key) > 180 || r.Kind != "worktree" || !r.Worktree.Valid(r.OwnerRunID) {
		return domain.PreservationSpec{}, domain.ErrInvalidRequest
	}
	return domain.PreservationSpec{OperationKey: key, Path: filepath.Join(s.path, operationID(key))}, nil
}
func (s *Store) validate(r domain.WorktreePreservation) error {
	expected, err := s.DescribePreservation(r.Spec.OperationKey, r.Resource)
	if err != nil {
		return err
	}
	if !r.Spec.Valid() || expected.Path != r.Spec.Path || !gitadapter.ValidOID(r.ExpectedTip) || len(r.RequiredObjects) == 0 || len(r.RequiredObjects) > 128 || r.Resource.Ownership != "exclusive" || r.Resource.CleanupPhase != "post_run" || (r.Resource.State != "present" && r.Resource.State != "retiring") {
		return domain.ErrConflict
	}
	for _, oid := range r.RequiredObjects {
		if !gitadapter.ValidOID(oid) {
			return domain.ErrInvalidRequest
		}
	}
	return nil
}
func (s *Store) Preserve(ctx context.Context, r domain.WorktreePreservation) (domain.PreservedResult, error) {
	if err := s.validate(r); err != nil {
		return domain.PreservedResult{}, err
	}
	id := operationID(r.Spec.OperationKey)
	record, err := s.readReceipt(id)
	if err == nil {
		if !reflect.DeepEqual(record.Request, r) {
			return domain.PreservedResult{}, domain.ErrConflict
		}
		if !record.Result.Manifest.Valid() {
			if err := s.revalidate(ctx, id, &record); err != nil {
				return domain.PreservedResult{}, err
			}
		}
		if err := s.verifyResult(ctx, record.Result); err != nil {
			return domain.PreservedResult{}, err
		}
		if err := s.removeScratch(id, &record); err != nil {
			return domain.PreservedResult{}, err
		}
		return record.Result, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return domain.PreservedResult{}, err
	}
	if err := s.inspectSource(ctx, r); err != nil {
		return domain.PreservedResult{}, err
	}
	if _, err := s.root.Lstat(id); !errors.Is(err, os.ErrNotExist) {
		return domain.PreservedResult{}, domain.ErrConflict
	}
	record = receipt{Request: r}
	if err := s.writeReceipt(id, record, true); err != nil {
		return domain.PreservedResult{}, err
	}
	if err := s.root.Mkdir(id, 0700); err != nil {
		return domain.PreservedResult{}, err
	}
	record.Directory, err = ownedfs.Inspect(s.root, id)
	if err != nil {
		return domain.PreservedResult{}, err
	}
	if err := s.writeReceipt(id, record, false); err != nil {
		return domain.PreservedResult{}, err
	}
	result, err := s.export(ctx, r)
	if err != nil {
		return domain.PreservedResult{}, err
	}
	record.Result = result
	record.RestoreDirectory, err = ownedfs.Inspect(s.root, id+"/restore.git")
	if err != nil {
		return domain.PreservedResult{}, err
	}
	if err := s.writeReceipt(id, record, false); err != nil {
		return domain.PreservedResult{}, err
	}
	if err := s.removeScratch(id, &record); err != nil {
		return domain.PreservedResult{}, err
	}
	return result, nil
}
func (s *Store) inspectSource(ctx context.Context, r domain.WorktreePreservation) error {
	snapshot, err := s.source.Inspect(ctx, r.Resource)
	if err != nil {
		return err
	}
	if snapshot.Path != r.Resource.Worktree.Path || snapshot.CommonDir != r.Resource.Worktree.CommonDir || snapshot.Branch != r.Resource.Worktree.Branch || snapshot.OID != r.ExpectedTip || snapshot.Dirty || len(snapshot.Ignored) > 0 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) export(ctx context.Context, r domain.WorktreePreservation) (domain.PreservedResult, error) {
	var result domain.PreservedResult
	bundle := filepath.Join(r.Spec.Path, "result.bundle")
	key := r.Spec.OperationKey
	if err := s.git.ExportBundle(ctx, key+":export", r.Resource.Worktree.RepoPath, r.Resource.Worktree.Branch, r.ExpectedTip, bundle); err != nil {
		return result, err
	}
	if err := s.git.VerifyBundleRestore(ctx, key+":restore", bundle, r.Resource.Worktree.Branch, r.ExpectedTip, r.RequiredObjects, filepath.Join(r.Spec.Path, "restore.git")); err != nil {
		return result, err
	}
	if err := s.inspectSource(ctx, r); err != nil {
		return result, err
	}
	file, err := s.root.Open(operationID(key) + "/result.bundle")
	if err != nil {
		return result, err
	}
	staged, err := s.evidence.Stage(ctx, file, domain.MaxArtifactBytes)
	if err = errors.Join(err, file.Close()); err != nil {
		return result, err
	}
	result.Bundle, err = s.evidence.Finalize(ctx, staged)
	if err != nil {
		return result, err
	}
	return s.manifest(ctx, r, result)
}
func (s *Store) manifest(ctx context.Context, r domain.WorktreePreservation, result domain.PreservedResult) (domain.PreservedResult, error) {
	spec := r.Resource.Worktree
	manifest := domain.GitArchiveManifest{SchemaVersion: "git-archive-v1", ResourceID: r.Resource.ID, RunID: r.Resource.OwnerRunID, WorkspaceID: r.Resource.WorkspaceID, RepoPath: spec.RepoPath, CommonDir: spec.CommonDir, Branch: spec.Branch, ExpectedTip: r.ExpectedTip, RequiredObjects: r.RequiredObjects, Verification: "independent-bare-v1", Bundle: result.Bundle}
	raw, err := domain.EncodeStrict(manifest)
	if err != nil {
		return result, err
	}
	staged, err := s.evidence.Stage(ctx, bytes.NewReader(raw), domain.MaxArtifactBytes)
	if err != nil {
		return result, err
	}
	result.Manifest, err = s.evidence.Finalize(ctx, staged)
	return result, err
}
func (s *Store) verifyResult(ctx context.Context, r domain.PreservedResult) error {
	if err := s.evidence.Verify(ctx, r.Manifest); err != nil {
		return err
	}
	return s.evidence.Verify(ctx, r.Bundle)
}
func (s *Store) ObservePreserved(ctx context.Context, r domain.WorktreePreservation) (domain.PreservedResult, error) {
	if err := s.validate(r); err != nil {
		return domain.PreservedResult{}, err
	}
	id := operationID(r.Spec.OperationKey)
	record, err := s.readReceipt(id)
	if err != nil {
		return domain.PreservedResult{}, err
	}
	if !reflect.DeepEqual(record.Request, r) || !record.Removed {
		return domain.PreservedResult{}, domain.ErrConflict
	}
	if _, err := s.root.Lstat(id); !errors.Is(err, os.ErrNotExist) {
		return domain.PreservedResult{}, domain.ErrConflict
	}
	return record.Result, s.verifyResult(ctx, record.Result)
}
func (s *Store) readReceipt(id string) (receipt, error) {
	var record receipt
	file, err := s.root.Open("retired/" + id + ".json")
	if err != nil {
		return record, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err = errors.Join(err, file.Close()); err != nil {
		return record, err
	}
	err = domain.DecodeStrict(raw, &record)
	return record, err
}
func (s *Store) writeReceipt(id string, r receipt, create bool) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	return ownedfs.WriteReceipt(s.root, "retired/"+id+".json", raw, create)
}
