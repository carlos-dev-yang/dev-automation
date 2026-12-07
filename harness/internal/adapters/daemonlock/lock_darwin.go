//go:build darwin

// Package daemonlock owns the runtime process singleton, not workspace execution
// authority. The lock file is never removed; PID contents have no authority.
package daemonlock

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"sync"
)

type Lock struct {
	mu   sync.Mutex
	file *os.File
}

func Acquire(path string) (result *Lock, outErr error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, domain.ErrInvalidRequest
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := root.Close(); err != nil {
			if result != nil {
				err = errors.Join(err, result.Close())
				result = nil
			}
			outErr = errors.Join(outErr, err)
		}
	}()
	file, err := root.OpenFile("daemon.lock", os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	stat, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if !stat.Mode().IsRegular() {
		return nil, errors.Join(domain.ErrConflict, file.Close())
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = domain.ErrConflict
		}
		return nil, errors.Join(err, file.Close())
	}
	return &Lock{file: file}, nil
}
func (l *Lock) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	// Closing the sole owned descriptor releases the OS lock. Do not unlink it:
	// a new file at the same pathname would create a second independent lock.
	file := l.file
	l.file = nil
	return file.Close()
}
