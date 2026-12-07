package evidencefs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type Store struct{ root *os.Root }

var _ ports.EvidenceStore = (*Store)(nil)

func Open(path string) (*Store, error) {
	if !filepath.IsAbs(path) {
		return nil, domain.ErrInvalidRequest
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{"tmp", "objects"} {
		if err := root.MkdirAll(dir, 0700); err != nil {
			return nil, errors.Join(err, root.Close())
		}
	}
	return &Store{root: root}, nil
}
func (s *Store) Close() error { return s.root.Close() }

type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.source.Read(p)
}

func (s *Store) Stage(ctx context.Context, source io.Reader, limit int64) (stage domain.StagedArtifact, err error) {
	if limit <= 0 || limit > domain.MaxArtifactBytes || source == nil {
		return stage, domain.ErrInvalidRequest
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		return stage, err
	}
	stage.ID = hex.EncodeToString(id)
	name := "tmp/" + stage.ID
	f, err := s.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return stage, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.root.Remove(name))
		}
	}()
	digest := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, digest), io.LimitReader(contextReader{ctx: ctx, source: source}, limit+1))
	if n > limit {
		copyErr = errors.Join(copyErr, fmt.Errorf("%w: artifact size limit", domain.ErrInvalidRequest))
	}
	syncErr := f.Sync()
	err = errors.Join(copyErr, syncErr, f.Close(), ctx.Err())
	if err != nil {
		return stage, err
	}
	hash := hex.EncodeToString(digest.Sum(nil))
	stage.Ref = domain.ArtifactRef{ID: "sha256:" + hash, Hash: hash, Size: n}
	return stage, nil
}
func (s *Store) Finalize(ctx context.Context, stage domain.StagedArtifact) (domain.ArtifactRef, error) {
	id, err := hex.DecodeString(stage.ID)
	if err != nil || len(id) != 16 || hex.EncodeToString(id) != stage.ID || !stage.Ref.Valid() {
		return domain.ArtifactRef{}, domain.ErrInvalidRequest
	}
	source := "tmp/" + stage.ID
	if _, err := s.readVerified(ctx, source, stage.Ref); err != nil {
		return domain.ArtifactRef{}, err
	}
	target := "objects/" + stage.Ref.Hash
	// Exclusive link never overwrites an existing object, including a corrupt one.
	if err := s.root.Link(source, target); err != nil && !errors.Is(err, fs.ErrExist) {
		return domain.ArtifactRef{}, err
	}
	if err := s.Verify(ctx, stage.Ref); err != nil {
		return domain.ArtifactRef{}, err
	}
	if err := s.syncDir("objects"); err != nil {
		return domain.ArtifactRef{}, err
	}
	if err := s.root.Remove(source); err != nil {
		return domain.ArtifactRef{}, err
	}
	if err := s.syncDir("tmp"); err != nil {
		return domain.ArtifactRef{}, err
	}
	return stage.Ref, nil
}
func (s *Store) syncDir(name string) error {
	dir, err := s.root.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
func (s *Store) Read(ctx context.Context, ref domain.ArtifactRef) ([]byte, error) {
	if !ref.Valid() {
		return nil, domain.ErrInvalidRequest
	}
	return s.readVerified(ctx, "objects/"+ref.Hash, ref)
}
func (s *Store) Verify(ctx context.Context, ref domain.ArtifactRef) error {
	_, err := s.Read(ctx, ref)
	return err
}
func (s *Store) readVerified(ctx context.Context, name string, ref domain.ArtifactRef) ([]byte, error) {
	f, err := s.root.Open(name)
	if err != nil {
		return nil, errors.Join(domain.ErrEvidenceUnavailable, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != ref.Size {
		return nil, domain.ErrEvidenceUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx: ctx, source: f}, ref.Size+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != ref.Size || hex.EncodeToString(sum[:]) != ref.Hash {
		return nil, domain.ErrEvidenceUnavailable
	}
	return data, nil
}
