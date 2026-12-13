package preservation

import (
	"errors"
	"os"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/ownedfs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// The bare restore tree is generated exclusively by trusted Git commands, never
// exposed as a user/AI workspace. Only these two recorded scratch entries may be
// removed. This permission does not apply to runtime cwd or repository worktrees.
func (s *Store) removeScratch(id string, r *receipt) (outErr error) {
	if r.Revalidated {
		return s.retainInterrupted(id, r)
	}
	identity, err := ownedfs.Inspect(s.root, id)
	if errors.Is(err, os.ErrNotExist) {
		r.Removed = true
		return s.writeReceipt(id, *r, false)
	}
	if err != nil {
		return err
	}
	if r.Removed || identity != r.Directory || identity.Inode == 0 {
		return domain.ErrConflict
	}
	root, err := s.root.OpenRoot(id)
	if err != nil {
		return err
	}
	defer func() { outErr = errors.Join(outErr, root.Close()) }()
	opened, err := ownedfs.Inspect(root, ".")
	if err != nil || opened != identity {
		return errors.Join(domain.ErrConflict, err)
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	if err = errors.Join(err, dir.Close()); err != nil {
		return err
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "result.bundle":
			info, err := root.Lstat(entry.Name())
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return domain.ErrConflict
			}
		case "restore.git":
			identity, err := ownedfs.Inspect(root, entry.Name())
			if err != nil {
				return err
			}
			if identity != r.RestoreDirectory || identity.Inode == 0 {
				return domain.ErrConflict
			}
		default:
			return domain.ErrConflict
		}
	}
	for _, entry := range entries {
		// Root confines this explicitly owned private subtree and does not follow
		// links out of it. Replacement of its top-level identity was rejected above.
		if err := root.RemoveAll(entry.Name()); err != nil {
			return err
		}
	}
	current, err := ownedfs.Inspect(s.root, id)
	if err != nil || current != r.Directory {
		return errors.Join(domain.ErrConflict, err)
	}
	if err := s.root.Remove(id); err != nil {
		return err
	}
	r.Removed = true
	return s.writeReceipt(id, *r, false)
}
