package workspace

import (
	"context"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func treeIdentity(path string) (string, uint64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() {
		return "", 0, domain.ErrConflict
	}
	return fmt.Sprint(stat.Dev), stat.Ino, nil
}
func checkTree(ctx context.Context, path string, m marker) (int64, error) {
	dev, ino, err := treeIdentity(path)
	if err != nil || dev != m.Device || ino != m.Inode || ino == 0 {
		return 0, domain.ErrConflict
	}
	parent, _, err := treeIdentity(filepath.Dir(path))
	if err != nil || parent != dev {
		return 0, domain.ErrConflict
	}
	var size int64
	err = filepath.WalkDir(path, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || fmt.Sprint(stat.Dev) != dev {
			return domain.ErrConflict
		}
		if info.Mode().IsRegular() {
			size += info.Size()
		}
		return nil
	})
	return size, err
}
