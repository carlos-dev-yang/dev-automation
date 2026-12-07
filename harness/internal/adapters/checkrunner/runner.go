package checkrunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type Process interface {
	ObserveOperationAbsent(context.Context, string) error
	RemoveOperation(context.Context, string, process.Handle) error
	ObserveOperationRemoved(context.Context, string, process.Handle) error
	Start(context.Context, process.Spec) (process.StartResult, error)
	Observe(context.Context, process.Handle) (process.Observation, error)
	Stop(context.Context, process.Handle, time.Duration) (process.Observation, error)
	Collect(context.Context, process.Handle) (process.Output, error)
	Lookup(context.Context, string) (process.Handle, error)
	RecoverIdentity(context.Context, string, process.Handle) (process.Handle, error)
}
type Source interface {
	Inspect(context.Context, domain.Resource) (gitadapter.Snapshot, error)
}
type Command struct {
	Executable string
	Env        []string
}
type Runner struct {
	process  Process
	source   Source
	store    ports.EvidenceStore
	commands map[string]Command
}

func New(p Process, source Source, store ports.EvidenceStore, commands map[string]Command) (*Runner, error) {
	if p == nil || source == nil || store == nil {
		return nil, domain.ErrInvalidRequest
	}
	r := &Runner{process: p, source: source, store: store, commands: map[string]Command{}}
	for name, c := range commands {
		if name == "" || !filepath.IsAbs(c.Executable) {
			return nil, domain.ErrInvalidRequest
		}
		c.Env = slices.Clone(c.Env)
		r.commands[name] = c
	}
	return r, nil
}
func valid(r domain.CheckExecution) bool {
	if r.AdvisoryID != "" && (r.BatchID != "" || string(r.AdvisoryID) != r.OperationKey) {
		return false
	}
	return r.OperationKey != "" && filepath.IsAbs(r.CWD) && r.Spec.Valid() && r.Target.Valid() && r.Target.Kind == domain.TargetCommit && r.Resource.State == "present" && r.Resource.Worktree.Valid(r.Resource.OwnerRunID) && r.CWD == r.Resource.Worktree.Path
}
func (r *Runner) Execute(ctx context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	if !valid(req) {
		return domain.CheckResult{}, domain.ErrInvalidRequest
	}
	before, err := r.source.Inspect(ctx, req.Resource)
	if err != nil {
		return domain.CheckResult{}, err
	}
	if req.AdvisoryID == "" && (before.Dirty || before.OID != req.Target.Commit.OID) {
		return r.saveUnstartedResult(ctx, req, true, "source_not_candidate")
	}
	command, ok := r.commands[req.Spec.Command]
	if !ok {
		return r.saveUnstartedResult(ctx, req, false, "unsupported_command")
	}
	started, err := r.process.Start(ctx, process.Spec{OperationKey: req.OperationKey, Executable: command.Executable, Args: slices.Clone(req.Spec.Args), CWD: req.CWD, Env: command.Env, Timeout: time.Duration(req.Spec.TimeoutMillis) * time.Millisecond, MaxOutputBytes: 1 << 20})
	if started.Outcome == "not_started" {
		return r.saveUnstartedResult(ctx, req, false, "not_started")
	}
	if err != nil || started.Outcome != "started" {
		cause := errors.Join(err, domain.ErrConflict)
		if started.Handle.StartIdentity != "" && started.Handle.PID > 0 {
			result, recoveryErr := r.recoverHandle(ctx, req, started.Handle)
			if recoveryErr == nil {
				return result, nil
			}
			cause = errors.Join(cause, recoveryErr)
		}
		return domain.CheckResult{}, &process.ExecutionError{Handle: started.Handle, Cause: cause}
	}
	return r.wait(ctx, req, started.Handle)
}
func (r *Runner) wait(ctx context.Context, req domain.CheckExecution, h process.Handle) (domain.CheckResult, error) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		observed, err := r.process.Observe(ctx, h)
		if err != nil || ctx.Err() != nil {
			return r.recoverHandle(ctx, req, h)
		}
		switch observed.State {
		case "exited":
			out, err := r.process.Collect(ctx, h)
			if err != nil {
				return domain.CheckResult{}, err
			}
			return r.finish(ctx, req, out, false)
		case "running":
		default:
			return domain.CheckResult{}, domain.ErrConflict
		}
		select {
		case <-ctx.Done():
			return r.recoverHandle(ctx, req, h)
		case <-ticker.C:
		}
	}
}
func (r *Runner) Recover(ctx context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	if !valid(req) {
		return domain.CheckResult{}, domain.ErrInvalidRequest
	}
	h, err := r.process.Lookup(ctx, req.OperationKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && req.PartialHandle == (domain.ExecutionHandle{}) {
			if absent := r.process.ObserveOperationAbsent(ctx, req.OperationKey); absent != nil {
				return domain.CheckResult{}, errors.Join(err, absent)
			}
			return r.saveUnstartedResult(ctx, req, false, "recovered_capture_absent")
		}
		return domain.CheckResult{}, err
	}
	if req.PartialHandle.StartIdentity != "" {
		hint := req.PartialHandle
		if hint.Adapter != "process" || hint.PID <= 0 || hint.PID != hint.GroupID || (h.PID != 0 && (h.PID != hint.PID || h.GroupID != hint.GroupID || h.StartIdentity != hint.StartIdentity)) {
			return domain.CheckResult{}, domain.ErrConflict
		}
		h.PID = hint.PID
		h.GroupID = hint.GroupID
		h.StartIdentity = hint.StartIdentity
		h, err = r.process.RecoverIdentity(ctx, req.OperationKey, h)
		if err != nil {
			return domain.CheckResult{}, err
		}
	}
	return r.recoverHandle(ctx, req, h)
}
func (r *Runner) recoverHandle(ctx context.Context, req domain.CheckExecution, h process.Handle) (domain.CheckResult, error) {
	management, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	observed, err := r.process.Stop(management, h, 100*time.Millisecond)
	if err != nil {
		return domain.CheckResult{}, err
	}
	if observed.State != "exited" && observed.State != "absent_confirmed" {
		return domain.CheckResult{}, domain.ErrConflict
	}
	if observed.NotStartedConfirmed {
		return r.saveUnstartedResult(management, req, false, "recovered_not_started")
	}
	out, err := r.process.Collect(management, h)
	if err != nil {
		return domain.CheckResult{}, err
	}
	return r.finish(management, req, out, true)
}
func (r *Runner) finish(ctx context.Context, req domain.CheckExecution, out process.Output, interrupted bool) (domain.CheckResult, error) {
	management, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	defer cancel()
	after, err := r.source.Inspect(management, req.Resource)
	if err != nil {
		return domain.CheckResult{}, err
	}
	changed := after.Dirty || after.OID != req.Target.Commit.OID
	verdict := domain.Pass
	reason := "completed"
	switch {
	case changed && req.AdvisoryID == "":
		verdict = domain.Error
		reason = "check_mutated_source"
	case interrupted:
		verdict = domain.Error
		reason = "recovered_interruption"
	case out.Truncated || out.TimedOut || !out.ExitKnown:
		verdict = domain.Error
		reason = "incomplete_execution"
	case out.ExitCode != 0:
		verdict = domain.Fail
		reason = "check_failed"
	}
	var observation *domain.TargetObservation
	if req.AdvisoryID != "" {
		observation = &domain.TargetObservation{Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: req.Target.Commit.RepoID, OID: after.OID}}, Dirty: after.Dirty}
	}
	return r.saveObservedResult(management, req, out, verdict, changed, reason, observation)
}
func (r *Runner) saveUnstartedResult(ctx context.Context, req domain.CheckExecution, changed bool, reason string) (domain.CheckResult, error) {
	return r.saveObservedResult(ctx, req, process.Output{}, domain.Error, changed, reason, nil)
}
func (r *Runner) saveObservedResult(ctx context.Context, req domain.CheckExecution, out process.Output, verdict domain.Verdict, changed bool, reason string, observation *domain.TargetObservation) (domain.CheckResult, error) {
	result := domain.CheckResult{ID: req.Spec.ID, Target: req.Target, DefinitionHash: req.Spec.DefinitionHash, Verdict: verdict, SourceChanged: changed}
	if req.AdvisoryID != "" {
		result.Advisory, result.Target, result.ObservedSource = true, domain.Target{}, observation
	}
	// Capture identity is persisted with the output before any cleanup can occur.
	handle, err := r.process.Lookup(ctx, req.OperationKey)
	if err != nil && (!errors.Is(err, os.ErrNotExist) || !unstartedReason(reason)) {
		return result, err
	}
	raw, err := json.Marshal(checkEvidence{SchemaVersion: "v2", Advisory: result.Advisory, ObservedSource: observation, OperationKey: req.OperationKey, Handle: handle, CheckID: req.Spec.ID, Reason: reason, Stdout: out.Stdout, Stderr: out.Stderr, ExitKnown: out.ExitKnown, ExitCode: out.ExitCode, Truncated: out.Truncated, TimedOut: out.TimedOut})
	if err != nil {
		return result, err
	}
	stage, err := r.store.Stage(ctx, bytes.NewReader(raw), checkEvidenceMaxBytes)
	if err != nil {
		return result, err
	}
	result.Output, err = r.store.Finalize(ctx, stage)
	return result, err
}
