package process

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type liveProcess struct {
	started    time.Time
	mu         sync.Mutex
	record     record
	done       chan struct{}
	persistErr error
}
type Manager struct {
	persistRecord func(record) error
	lifecycle     sync.Mutex
	closed        bool
	root          *os.Root
	mu            sync.Mutex
	live          map[string]*liveProcess
	wg            sync.WaitGroup
}

func Open(path string) (*Manager, error) {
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
	m := &Manager{root: root, live: map[string]*liveProcess{}}
	m.persistRecord = m.writeRecord
	return m, nil
}
func (m *Manager) Close() error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed {
		return nil
	}
	m.mu.Lock()
	for _, p := range m.live {
		select {
		case <-p.done:
		default:
			m.mu.Unlock()
			return domain.ErrConflict
		}
	}
	m.mu.Unlock()
	m.wg.Wait()
	m.closed = true
	return m.root.Close()
}
func validSpec(s Spec) bool {
	return s.OperationKey != "" && len(s.OperationKey) <= 256 && filepath.IsAbs(s.Executable) && filepath.IsAbs(s.CWD) && s.Timeout > 0 && s.Timeout <= 24*time.Hour && s.MaxOutputBytes > 0 && s.MaxOutputBytes <= 64<<20 && len(s.Stdin) <= 4<<20
}
func (m *Manager) Start(ctx context.Context, spec Spec) (StartResult, error) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed {
		return StartResult{Outcome: "not_started"}, domain.ErrConflict
	}
	if !validSpec(spec) {
		return StartResult{Outcome: "not_started"}, domain.ErrInvalidRequest
	}
	if err := ctx.Err(); err != nil {
		return StartResult{Outcome: "not_started"}, err
	}
	id := operationID(spec.OperationKey)
	if _, err := m.root.Lstat("retired/" + id + ".json"); !errors.Is(err, os.ErrNotExist) {
		return StartResult{Outcome: "unknown", Handle: Handle{ID: id}}, errors.Join(domain.ErrConflict, err)
	}
	if err := m.root.Mkdir(id, 0700); err != nil {
		return StartResult{Outcome: "unknown", Handle: Handle{ID: id}}, errors.Join(domain.ErrConflict, err)
	}
	r := record{Handle: Handle{ID: id}, State: "prepared", MaxOutputBytes: spec.MaxOutputBytes}
	if err := m.persistRecord(r); err != nil {
		return StartResult{Outcome: "not_started", Handle: r.Handle}, err
	}
	stdout, err := m.outputFile(id, "stdout", spec.MaxOutputBytes)
	if err != nil {
		return StartResult{Outcome: "not_started", Handle: r.Handle}, err
	}
	stderr, err := m.outputFile(id, "stderr", spec.MaxOutputBytes)
	if err != nil {
		_, closeErr := stdout.finish()
		return StartResult{Outcome: "not_started", Handle: r.Handle}, errors.Join(err, closeErr)
	}
	r.State = "starting"
	if err := m.persistRecord(r); err != nil {
		return failedBeforeSpawn(stdout, stderr, r.Handle, err)
	}
	stdout.observe = spec.ObserveStdout
	cmd := command(spec, stdout, stderr)
	startedAt := time.Now()
	if err := cmd.Start(); err != nil {
		r.State = "not_started"
		_, outErr := stdout.finish()
		_, errErr := stderr.finish()
		r.OutputReady = outErr == nil && errErr == nil
		return StartResult{Outcome: "not_started", Handle: r.Handle}, errors.Join(err, outErr, errErr, m.persistRecord(r))
	}
	r.Handle.PID = cmd.Process.Pid
	r.Handle.GroupID = cmd.Process.Pid
	info, identityErr := identity(r.Handle.PID)
	if identityErr == nil {
		r.Handle.StartIdentity = info.Birth
		r.State = "running"
	} else {
		r.State = "unknown"
	}
	persistErr := m.persistRecord(r)
	p := &liveProcess{started: startedAt, record: r, done: make(chan struct{}), persistErr: persistErr}
	m.mu.Lock()
	m.live[id] = p
	m.mu.Unlock()
	m.wg.Add(2)
	go m.wait(cmd, p, stdout, stderr)
	go m.enforceDeadline(p, spec.Timeout)
	outcome := "started"
	if identityErr != nil || persistErr != nil {
		outcome = "unknown"
	}
	return StartResult{Outcome: outcome, Handle: r.Handle}, errors.Join(identityErr, persistErr)
}
func failedBeforeSpawn(stdout, stderr *cappedFile, h Handle, cause error) (StartResult, error) {
	_, a := stdout.finish()
	_, b := stderr.finish()
	return StartResult{Outcome: "not_started", Handle: h}, errors.Join(cause, a, b)
}
func (m *Manager) wait(cmd *exec.Cmd, p *liveProcess, stdout, stderr *cappedFile) {
	defer m.wg.Done()
	waitErr := cmd.Wait()
	outCut, outErr := stdout.finish()
	errCut, errErr := stderr.finish()
	p.mu.Lock()
	p.record.State = "exited"
	p.record.ElapsedMillis = domain.KnownInt64{Known: true, Value: time.Since(p.started).Milliseconds()}
	p.record.ExitKnown = cmd.ProcessState != nil
	if cmd.ProcessState != nil {
		p.record.ExitCode = cmd.ProcessState.ExitCode()
	}
	p.record.Truncated = outCut || errCut || errors.Is(waitErr, exec.ErrWaitDelay)
	var exitErr *exec.ExitError
	ioFailure := waitErr != nil && !errors.As(waitErr, &exitErr) && !errors.Is(waitErr, exec.ErrWaitDelay)
	p.record.OutputReady = outErr == nil && errErr == nil && !ioFailure
	p.persistErr = errors.Join(outErr, errErr, m.persistRecord(p.record))
	persisted := p.persistErr == nil
	p.mu.Unlock()
	close(p.done)
	if persisted {
		m.mu.Lock()
		delete(m.live, p.record.Handle.ID)
		m.mu.Unlock()
	}
}
func (m *Manager) enforceDeadline(p *liveProcess, timeout time.Duration) {
	defer m.wg.Done()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-p.done:
		return
	case <-timer.C:
	}
	p.mu.Lock()
	p.record.TimedOut = true
	handle := p.record.Handle
	p.persistErr = m.persistRecord(p.record)
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := m.Stop(ctx, handle, 100*time.Millisecond); err != nil {
		p.mu.Lock()
		p.persistErr = errors.Join(p.persistErr, err)
		p.mu.Unlock()
	}
}
func (m *Manager) recordFor(h Handle) (record, error) {
	if !validID(h.ID) {
		return record{}, domain.ErrInvalidRequest
	}
	m.mu.Lock()
	p := m.live[h.ID]
	m.mu.Unlock()
	var r record
	var err error
	if p != nil {
		p.mu.Lock()
		r = p.record
		p.mu.Unlock()
	} else {
		r, err = m.diskRecord(h.ID)
	}
	if err != nil {
		return r, err
	}
	if r.Handle != h {
		return r, domain.ErrConflict
	}
	return r, nil
}
