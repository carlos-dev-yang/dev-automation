package process

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io"
	"os"
	"sync"
)

type record struct {
	ElapsedMillis  domain.KnownInt64 `json:"elapsed_millis"`
	Handle         Handle            `json:"handle"`
	State          string            `json:"state"`
	ExitKnown      bool              `json:"exit_known"`
	ExitCode       int               `json:"exit_code"`
	Truncated      bool              `json:"truncated"`
	TimedOut       bool              `json:"timed_out"`
	OutputReady    bool              `json:"output_ready"`
	MaxOutputBytes int64             `json:"max_output_bytes"`
}

func operationID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
func validID(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == id
}
func (m *Manager) writeRecord(r record) error {
	data, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	path := r.Handle.ID + "/state.next"
	f, err := m.root.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	err = errors.Join(writeErr, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if err := m.root.Rename(path, r.Handle.ID+"/state.json"); err != nil {
		return err
	}
	dir, err := m.root.Open(r.Handle.ID)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
func (m *Manager) diskRecord(id string) (record, error) {
	var r record
	if !validID(id) {
		return r, domain.ErrInvalidRequest
	}
	f, err := m.root.Open(id + "/state.json")
	if err != nil {
		return r, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return r, err
	}
	err = domain.DecodeStrict(data, &r)
	return r, err
}

type cappedFile struct {
	observe   func([]byte)
	mu        sync.Mutex
	file      *os.File
	remaining int64
	truncated bool
	failure   error
}

func (w *cappedFile) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	original := len(data)
	if int64(len(data)) > w.remaining {
		data = data[:w.remaining]
		w.truncated = true
	}
	n, err := w.file.Write(data)
	w.remaining -= int64(n)
	if w.observe != nil && n > 0 {
		w.observe(data[:n])
	}
	if err != nil {
		w.failure = err
		return n, err
	}
	return original, nil
}
func (w *cappedFile) finish() (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.truncated, errors.Join(w.failure, w.file.Sync(), w.file.Close())
}
func (m *Manager) outputFile(id, name string, limit int64) (*cappedFile, error) {
	f, err := m.root.OpenFile(id+"/"+name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return &cappedFile{file: f, remaining: limit}, nil
}
func (m *Manager) readOutput(id, name string, limit int64) ([]byte, error) {
	if limit <= 0 || limit > 64<<20 {
		return nil, domain.ErrInvalidRequest
	}
	f, err := m.root.Open(id + "/" + name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, domain.ErrEvidenceUnavailable
	}
	return data, nil
}
