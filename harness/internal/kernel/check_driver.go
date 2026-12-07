package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
	"time"
)

type CheckDriver struct {
	service   *Service
	runner    ports.CheckRunner
	artifacts ports.ArtifactCheckRunner
}

type CheckDriverOption func(*CheckDriver)

func WithArtifactChecks(runner ports.ArtifactCheckRunner) CheckDriverOption {
	return func(d *CheckDriver) { d.artifacts = runner }
}
func NewCheckDriver(service *Service, runner ports.CheckRunner, options ...CheckDriverOption) *CheckDriver {
	d := &CheckDriver{service: service, runner: runner}
	for _, option := range options {
		option(d)
	}
	return d
}
func (d *CheckDriver) runnerFor(target domain.Target) (ports.CheckRunner, error) {
	runner := d.runner
	if target.Kind == domain.TargetArtifact {
		runner = d.artifacts
	}
	if runner == nil {
		return nil, domain.ErrUnsupported
	}
	return runner, nil
}
func (d *CheckDriver) Execute(ctx context.Context, batch, id string) error {
	request, err := d.request(ctx, batch, id, "pending")
	if err != nil {
		return err
	}
	runner, err := d.runnerFor(request.Target)
	if err != nil {
		return err
	}
	if request.Target.Kind == domain.TargetArtifact {
		if err := d.artifacts.Validate(request); err != nil {
			return err
		}
	}
	var capture *domain.CheckCapture
	if owner, ok := runner.(ports.CheckCaptureProvider); ok {
		spec, err := owner.DescribeCheckCapture(request)
		if err != nil {
			return err
		}
		capture = &spec
	}
	if _, err := d.service.beginCheck(ctx, batch, id, capture); err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, time.Duration(request.Spec.TimeoutMillis)*time.Millisecond)
	defer cancel()
	result, err := runner.Execute(work, request)
	if err != nil {
		return errors.Join(err, d.recordPartial(ctx, batch, id, err))
	} // issued effect remains unresolved; never mark cleanup complete.
	return d.record(ctx, batch, result)
}
func (d *CheckDriver) Recover(ctx context.Context, batch, id string) error {
	request, err := d.request(ctx, batch, id, "executing")
	if err != nil {
		return err
	}
	runner, err := d.runnerFor(request.Target)
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	defer cancel()
	result, err := runner.Recover(work, request)
	if err != nil {
		return err
	}
	return d.record(ctx, batch, result)
}
func (d *CheckDriver) record(ctx context.Context, batch string, result domain.CheckResult) error {
	record, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	return d.service.RecordCheck(record, batch, result)
}
func (d *CheckDriver) request(ctx context.Context, batch, id, state string) (domain.CheckExecution, error) {
	var request domain.CheckExecution
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		b, err := tx.ReadBatch(ctx, batch)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(b.Checks, func(c domain.CheckSpec) bool { return c.ID == id })
		if i < 0 {
			return domain.ErrInvalidRequest
		}
		effect, err := tx.ReadEffect(ctx, checkEffectID(batch, id))
		if err != nil {
			return err
		}
		if effect.State != state {
			return domain.ErrConflict
		}
		step, err := tx.ReadStep(ctx, b.StepID)
		if err != nil {
			return err
		}
		if b.Target.Kind == domain.TargetArtifact {
			request, err = artifactCheckRequest(ctx, tx, b, b.Checks[i], effect)
			return err
		}
		if step.Spec.WorkspaceID == "" {
			return domain.ErrUnsupported
		}
		workspace, err := tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
		if err != nil {
			return err
		}
		if workspace.OwnerRunID != b.RunID || workspace.Generation != b.Generation || workspace.Lifecycle != "active" || workspace.Reservation == "free" {
			return domain.ErrConflict
		}
		resource, err := checkResource(ctx, tx, b, workspace)
		if err != nil {
			return err
		}
		var recovery checkRecovery
		if err := domain.DecodeStrict([]byte(effect.Payload), &recovery); err != nil {
			return err
		}
		if recovery.BatchID != batch || recovery.CheckID != id {
			return domain.ErrConflict
		}
		request = domain.CheckExecution{BatchID: b.ID, Resource: resource, PartialHandle: recovery.Handle, OperationKey: string(effect.ID), CWD: workspace.Path, Spec: b.Checks[i], Target: b.Target}
		return nil
	})
	return request, err
}

type checkRecovery struct {
	BatchID string                 `json:"batch_id"`
	CheckID string                 `json:"check_id"`
	Handle  domain.ExecutionHandle `json:"partial_handle"`
}
type partialExecution interface{ PartialExecutionHandle() domain.ExecutionHandle }

func (d *CheckDriver) recordPartial(ctx context.Context, batch, id string, cause error) error {
	var partial partialExecution
	if !errors.As(cause, &partial) {
		return nil
	}
	handle := partial.PartialExecutionHandle()
	if handle.StartIdentity == "" || handle.PID <= 0 || handle.PID != handle.GroupID {
		return nil
	}
	raw, err := domain.EncodeStrict(checkRecovery{BatchID: batch, CheckID: id, Handle: handle})
	if err != nil {
		return err
	}
	record, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	return d.service.store.Transact(record, func(tx ports.StateTx) error {
		effect, err := tx.ReadEffect(record, checkEffectID(batch, id))
		if err != nil {
			return err
		}
		if effect.State != "executing" {
			return domain.ErrConflict
		}
		effect.Payload = string(raw)
		return tx.WriteManagedEffect(record, effect, "executing")
	})
}
func checkResource(ctx context.Context, tx ports.StateTx, b domain.EvaluationBatch, w domain.Workspace) (domain.Resource, error) {
	var r domain.Resource
	run, err := tx.ReadRun(ctx, b.RunID)
	if err != nil {
		return r, err
	}
	if b.Target.Kind != domain.TargetCommit || b.Target.Commit.RepoID != run.Request.RepoID {
		return r, domain.ErrUnauthorized
	}
	return ownedWorktree(ctx, tx, run, w)
}
func ownedWorktree(ctx context.Context, tx ports.StateTx, run domain.Run, w domain.Workspace) (domain.Resource, error) {
	var r domain.Resource
	project, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return r, err
	}
	if w.Mode != "run_worktree" || w.CreatedForRunID != run.ID || w.ProjectID != project.ID || w.RepoID != project.RepoID || run.Request.RepoID != project.RepoID {
		return r, domain.ErrUnauthorized
	}
	r, err = tx.ReadResource(ctx, "workspace:"+string(run.ID))
	if err != nil {
		return r, err
	}
	if r.OwnerRunID != run.ID || r.WorkspaceID != w.ID || r.State != "present" || r.Worktree.Path != w.Path || r.Worktree.RepoPath != project.RepoPath || r.Worktree.CommonDir != project.CommonDir {
		return r, domain.ErrConflict
	}
	return r, nil
}

// DrainRun recovers only already issued effects after dispatcher join. The
// caller's finite management boundary survives adapter cancellation detachment.
func (d *CheckDriver) DrainRun(ctx context.Context, id domain.RunID) error {
	if _, ok := ctx.Deadline(); !ok {
		return domain.ErrInvalidRequest
	}
	ctx = lifecycle.Bind(ctx, ctx)
	effects, err := d.service.store.RunEffects(ctx, id)
	if err != nil {
		return err
	}
	var failures []error
	for _, effect := range effects {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if effect.Kind == "advisory_check" && effect.State == "executing" {
			if err := d.RecoverAdvisory(ctx, effect.ID); err != nil {
				failures = append(failures, err)
			}
			continue
		}
		if effect.Kind != "run_check" || effect.State != "executing" {
			continue
		}
		var recovery checkRecovery
		if err := domain.DecodeStrict([]byte(effect.Payload), &recovery); err != nil {
			failures = append(failures, err)
			continue
		}
		if err := d.Recover(ctx, recovery.BatchID, recovery.CheckID); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
