package skillset

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Source interface {
	Names() ([]string, error)
	Files(string) ([]string, error)
	Read(string, string) ([]byte, error)
}
type fsSource struct{ fsys fs.FS }

// FromFS is for immutable object/snapshot providers. Host directories must use OpenLocal.
func FromFS(fsys fs.FS) Source { return fsSource{fsys: fsys} }
func names(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !entry.IsDir() || !namePattern.MatchString(entry.Name()) {
			return nil, domain.ErrInvalidRequest
		}
		result = append(result, entry.Name())
	}
	slices.Sort(result)
	return result, nil
}
func referencePath(name string) bool {
	return fs.ValidPath(name) && !strings.Contains(name, "\\") && name != "."
}
func files(fsys fs.FS) ([]string, error) {
	result := []string{}
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		// Freeze the entire bounded skill package, including assets and scripts. A bundle
		// exposes bytes, never execution authority, and cannot cross the skill root.
		if !referencePath(path) || entry.Type()&fs.ModeSymlink != 0 {
			return domain.ErrInvalidRequest
		}
		result = append(result, path)
		if len(result) > 1024 {
			return domain.ErrInvalidRequest
		}
		return nil
	})
	slices.Sort(result)
	return result, err
}
func boundedRead(fsys fs.FS, name string) (result []byte, outErr error) {
	if !referencePath(name) {
		return nil, domain.ErrInvalidRequest
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { outErr = errors.Join(outErr, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return nil, domain.ErrInvalidRequest
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, domain.ErrInvalidRequest
	}
	return data, nil
}
func (s fsSource) Names() ([]string, error) { return names(s.fsys) }
func (s fsSource) skill(name string) (fs.FS, error) {
	if !namePattern.MatchString(name) {
		return nil, domain.ErrInvalidRequest
	}
	return fs.Sub(s.fsys, name)
}
func (s fsSource) Files(name string) ([]string, error) {
	root, err := s.skill(name)
	if err != nil {
		return nil, err
	}
	return files(root)
}
func (s fsSource) Read(name, path string) ([]byte, error) {
	root, err := s.skill(name)
	if err != nil {
		return nil, err
	}
	return boundedRead(root, path)
}

type LocalSource struct{ root *os.Root }

func OpenLocal(path string) (*LocalSource, error) {
	if !filepath.IsAbs(path) {
		return nil, domain.ErrInvalidRequest
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	return &LocalSource{root: root}, nil
}
func (s *LocalSource) Close() error             { return s.root.Close() }
func (s *LocalSource) Names() ([]string, error) { return names(s.root.FS()) }
func (s *LocalSource) skill(name string) (*os.Root, error) {
	if !namePattern.MatchString(name) {
		return nil, domain.ErrInvalidRequest
	}
	return s.root.OpenRoot(name)
}
func (s *LocalSource) Files(name string) (result []string, outErr error) {
	root, err := s.skill(name)
	if err != nil {
		return nil, err
	}
	defer func() { outErr = errors.Join(outErr, root.Close()) }()
	return files(root.FS())
}
func (s *LocalSource) Read(name, path string) (result []byte, outErr error) {
	root, err := s.skill(name)
	if err != nil {
		return nil, err
	}
	defer func() { outErr = errors.Join(outErr, root.Close()) }()
	return boundedRead(root.FS(), path)
}
