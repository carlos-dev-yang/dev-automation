// Package ownedfs removes a registered private directory without recursive
// deletion. Durable callers retain the original directory identity in receipts.
package ownedfs

import (
	"errors"
	"io"
	"os"
	"syscall"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type Identity struct {
	Device int64  `json:"device"`
	Inode  uint64 `json:"inode"`
}

func Inspect(root *os.Root, name string) (Identity, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return Identity{}, err
	}
	return identity(info)
}
func identity(info os.FileInfo) (Identity, error) {
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return Identity{}, domain.ErrConflict
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return Identity{}, domain.ErrUnsupported
	}
	return Identity{Device: int64(stat.Dev), Inode: stat.Ino}, nil
}

// Remove maps allowed exact filenames to false and empty directory names to true.
// Unknown entries, links, nonempty subdirectories and replacement directories
// are retained for an explicit decision. No glob, prune or RemoveAll is used.
func Remove(root *os.Root, name string, expected Identity, allowed map[string]bool) (outErr error) {
	current, err := Inspect(root, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if current != expected || expected.Inode == 0 {
		return domain.ErrConflict
	}
	owned, err := root.OpenRoot(name)
	if err != nil {
		return err
	}
	defer func() { outErr = errors.Join(outErr, owned.Close()) }()
	dir, err := owned.Open(".")
	if err != nil {
		return err
	}
	info, err := dir.Stat()
	if err != nil {
		return errors.Join(err, dir.Close())
	}
	opened, err := identity(info)
	if err != nil || opened != expected {
		return errors.Join(domain.ErrConflict, err, dir.Close())
	}
	entries, err := dir.ReadDir(len(allowed) + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if err = errors.Join(err, dir.Close()); err != nil {
		return err
	}
	if len(entries) > len(allowed) {
		return domain.ErrConflict
	}
	for _, entry := range entries {
		emptyDir, ok := allowed[entry.Name()]
		if !ok {
			return domain.ErrConflict
		}
		info, err := owned.Lstat(entry.Name())
		if err != nil {
			return err
		}
		if emptyDir {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return domain.ErrConflict
			}
			child, err := owned.Open(entry.Name())
			if err != nil {
				return err
			}
			contents, err := child.Readdirnames(1)
			if errors.Is(err, io.EOF) {
				err = nil
			}
			if err = errors.Join(err, child.Close()); err != nil {
				return err
			}
			if len(contents) != 0 {
				return domain.ErrConflict
			}
		} else if !info.Mode().IsRegular() {
			return domain.ErrConflict
		}
	}
	for _, entry := range entries {
		if err := owned.Remove(entry.Name()); err != nil {
			return err
		}
	}
	current, err = Inspect(root, name)
	if err != nil {
		return err
	}
	if current != expected {
		return domain.ErrConflict
	}
	return root.Remove(name)
}

func WriteReceipt(root *os.Root, name string, raw []byte, create bool) error {
	path := name
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if !create {
		path += ".next"
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := root.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if !create {
		if err := root.Rename(path, name); err != nil {
			return err
		}
	}
	dir, err := root.Open("retired")
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
