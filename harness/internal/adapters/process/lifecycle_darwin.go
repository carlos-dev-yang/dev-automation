package process

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"golang.org/x/sys/unix"
	"time"
)

func (m *Manager) Observe(ctx context.Context, h Handle) (Observation, error) {
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	r, err := m.recordFor(h)
	if err != nil {
		return Observation{State: "unknown"}, err
	}
	observed := Observation{State: "unknown", ExitKnown: r.ExitKnown, ExitCode: r.ExitCode, TimedOut: r.TimedOut}
	if r.State == "prepared" || r.State == "not_started" {
		observed.State = "absent_confirmed"
		observed.NotStartedConfirmed = true
		return observed, nil
	}
	if h.PID <= 0 || h.GroupID != h.PID || h.StartIdentity == "" {
		return observed, nil
	}
	current, err := identity(h.PID)
	if err == nil && current.Birth != h.StartIdentity {
		return observed, nil
	}
	if err != nil && !absent(err) {
		return observed, err
	}
	if err == nil && !current.Zombie {
		observed.State = "running"
		return observed, nil
	}
	members, err := groupMembers(h.GroupID)
	if err != nil {
		return observed, err
	}
	if len(members) == 0 {
		observed.State = "exited"
	}
	return observed, nil
}
func (m *Manager) Stop(ctx context.Context, h Handle, grace time.Duration) (Observation, error) {
	if grace < 0 || grace > time.Second {
		return Observation{}, domain.ErrInvalidRequest
	}
	observed, err := m.Observe(ctx, h)
	if err != nil {
		return observed, err
	}
	if observed.State == "exited" || observed.State == "absent_confirmed" {
		return observed, nil
	}
	if observed.State != "running" {
		return observed, domain.ErrConflict
	}
	return m.stopRunning(ctx, h, grace)
}
func (m *Manager) stopRunning(ctx context.Context, h Handle, grace time.Duration) (Observation, error) {
	observed := Observation{State: "running"}
	// Capture birth identities before signalling; surviving known children may be killed individually.
	members, err := groupMembers(h.GroupID)
	if err != nil {
		return observed, err
	}
	current, err := identity(h.PID)
	if absent(err) {
		// The owned leader may finish naturally after Observe. Re-observe the
		// entire group; absence of the leader alone never proves quiescence.
		return m.Observe(ctx, h)
	}
	if err != nil || current.Birth != h.StartIdentity || current.GroupID != h.GroupID {
		return Observation{State: "unknown"}, errors.Join(domain.ErrConflict, err)
	}
	if err := unix.Kill(-h.GroupID, unix.SIGTERM); err != nil && !absent(err) {
		return observed, err
	}
	deadline := time.Now().Add(grace)
	killed := false
	for {
		live, err := groupMembers(h.GroupID)
		if err != nil {
			return Observation{State: "unknown"}, err
		}
		if len(live) == 0 {
			return m.Observe(ctx, h)
		}
		if !killed && !time.Now().Before(deadline) {
			if err := killKnown(live, members); err != nil {
				return Observation{State: "unknown"}, err
			}
			killed = true
		}
		select {
		case <-ctx.Done():
			return Observation{State: "unknown"}, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
func killKnown(live, known []processIdentity) error {
	for _, member := range live {
		owned := false
		for _, original := range known {
			if member.PID == original.PID && member.Birth == original.Birth {
				owned = true
				break
			}
		}
		if !owned {
			return domain.ErrConflict
		}
		current, err := identity(member.PID)
		if absent(err) {
			continue
		}
		if err != nil {
			return err
		}
		if current.Birth != member.Birth || current.GroupID != member.GroupID {
			return domain.ErrConflict
		}
		if err := unix.Kill(member.PID, unix.SIGKILL); err != nil && !absent(err) {
			return err
		}
	}
	return nil
}
func (m *Manager) Collect(ctx context.Context, h Handle) (Output, error) {
	if err := m.settleLocal(ctx, h); err != nil {
		return Output{}, err
	}
	observed, err := m.Observe(ctx, h)
	if err != nil {
		return Output{}, err
	}
	if observed.State != "exited" && observed.State != "absent_confirmed" {
		return Output{}, domain.ErrConflict
	}
	r, err := m.recordFor(h)
	if err != nil {
		return Output{}, err
	}
	if !r.OutputReady {
		return Output{}, domain.ErrEvidenceUnavailable
	}
	out, err := m.readOutput(h.ID, "stdout", r.MaxOutputBytes)
	if err != nil {
		return Output{}, err
	}
	stderr, err := m.readOutput(h.ID, "stderr", r.MaxOutputBytes)
	if err != nil {
		return Output{}, err
	}
	return Output{ElapsedMillis: r.ElapsedMillis, Stdout: out, Stderr: stderr, Truncated: r.Truncated, ExitKnown: r.ExitKnown, ExitCode: r.ExitCode, TimedOut: r.TimedOut}, nil
}

func (m *Manager) settleLocal(ctx context.Context, h Handle) error {
	m.mu.Lock()
	p := m.live[h.ID]
	m.mu.Unlock()
	if p == nil {
		return nil
	}
	p.mu.Lock()
	matches := p.record.Handle == h
	p.mu.Unlock()
	if !matches {
		return domain.ErrConflict
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.record.Handle != h {
		return domain.ErrConflict
	}
	if p.persistErr != nil && p.record.OutputReady {
		p.persistErr = m.persistRecord(p.record)
	}
	return p.persistErr
}
