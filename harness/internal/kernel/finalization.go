package kernel

import (
	"context"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// FinalizationDriver performs only terminal resource management. It never
// allocates an AI Attempt, changes the Run outcome or issues integration writes.
type FinalizationDriver struct {
	branch    ports.BranchRemover
	preserver ports.ResultPreserver
	workspace ports.WorkspaceRemover
	service   *Service
	runtime   ports.RuntimeCleaner
}

func NewFinalizationDriver(s *Service, runtime ports.RuntimeCleaner, options ...FinalizationOption) *FinalizationDriver {
	d := &FinalizationDriver{service: s, runtime: runtime}
	for _, option := range options {
		option(d)
	}
	return d
}

type cleanupPayload struct {
	ResourceID string `json:"resource_id"`
	Version    int64  `json:"version"`
	LastError  string `json:"last_error"`
}
type cleanupGrant struct {
	effect  domain.Effect
	request domain.RuntimeCleanup
}

func cleanupKey(resource string) string { return "cleanup_runtime:" + resource }

func (d *FinalizationDriver) Advance(ctx context.Context, id domain.RunID) (domain.Finalization, error) {
	f, err := d.start(ctx, id)
	if err != nil || f.Status == "complete" {
		return f, err
	}
	resources, err := d.service.store.Resources(ctx, id)
	if err != nil {
		return f, err
	}
	var callErrors []error
	for _, r := range resources {
		if r.Kind == "worktree" && r.State != "removed" {
			if handled, err := d.disposeTerminal(ctx, id, r); handled || err != nil {
				if err != nil {
					callErrors = append(callErrors, err)
				}
				continue
			}
			if err := d.advanceWorktree(ctx, id, r); err != nil {
				callErrors = append(callErrors, err)
			}
			if err := d.advanceBranch(ctx, id, r); err != nil {
				callErrors = append(callErrors, err)
			}
			continue
		}
		if r.State == "removed" || (r.Kind != "local_execution" && r.Kind != "check_capture") {
			continue
		}
		grant, taken, err := d.beginRuntime(ctx, id, r.ID)
		if err != nil {
			callErrors = append(callErrors, err)
			continue
		}
		if !taken {
			continue
		}
		work, cancel := context.WithDeadline(lifecycle.Detach(ctx), time.UnixMilli(grant.effect.ManagementDeadline))
		callErr := d.verifyRuntime(work, grant.request)
		if callErr == nil {
			if d.runtime == nil {
				callErr = domain.ErrUnsupported
			} else {
				callErr = d.runtime.RemoveRuntime(work, grant.request)
			}
		}
		cancel()
		record, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
		recordErr := d.recordRuntime(record, grant, callErr)
		done()
		if err := errors.Join(callErr, recordErr); err != nil {
			callErrors = append(callErrors, err)
		}
	}
	f, err = d.refresh(ctx, id)
	return f, errors.Join(append(callErrors, err)...)
}

func (d *FinalizationDriver) start(ctx context.Context, id domain.RunID) (domain.Finalization, error) {
	f, err := d.service.store.ReadFinalization(ctx, id)
	if err != nil {
		return f, err
	}
	if f.Status == "complete" {
		return f, nil
	}
	if err := d.service.verifyEvidence(ctx, f.Manifest); err != nil {
		return f, err
	}
	err = d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		r, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if !r.Status.Terminal() {
			return domain.ErrConflict
		}
		f, err = tx.ReadFinalization(ctx, id)
		if err != nil {
			return err
		}
		if f.PolicyVersion != "local-v1" {
			return domain.ErrUnsupported
		}
		effect, err := tx.ReadEffect(ctx, f.EffectID)
		if err != nil {
			return err
		}
		if effect.Kind != "post_run_finalize" || effect.RunID != id {
			return domain.ErrConflict
		}
		if effect.State == "pending" {
			effect.State = "executing"
			effect.ManagementDeadline = d.service.now().UTC().Add(5 * time.Minute).UnixMilli()
			if err := tx.WriteManagedEffect(ctx, effect, "pending"); err != nil {
				return err
			}
		} else if effect.State != "executing" {
			return domain.ErrConflict
		}
		return nil
	})
	return f, err
}

func runtimeCleanup(ctx context.Context, tx ports.StateTx, r domain.Resource) (domain.RuntimeCleanup, error) {
	var request domain.RuntimeCleanup
	if r.Kind == "check_capture" {
		return checkCaptureCleanup(ctx, tx, r)
	}
	if r.Kind != "local_execution" || r.Ownership != "exclusive" || r.CleanupPhase != "post_run" || r.Runtime == nil || !r.Runtime.Valid() {
		return request, domain.ErrConflict
	}
	a, err := tx.ReadAttempt(ctx, r.Runtime.AttemptID)
	if err != nil {
		return request, err
	}
	if a.RunID != r.OwnerRunID || r.ID != "execution:"+string(a.ID) || a.Status != domain.AttemptExited || !a.CleanupComplete {
		return request, domain.ErrConflict
	}
	start, err := tx.FindStartEffect(ctx, a.ID)
	if err != nil {
		return request, err
	}
	if start.ID != r.EffectID {
		return request, domain.ErrConflict
	}
	if a.Handle.Adapter == "local" && a.StartOutcome != "not_started" && a.RawOutputRef == "" {
		return request, domain.ErrEvidenceUnavailable
	}
	request.Resource = r
	request.Attempt = a
	request.Input, err = tx.ReadArtifact(ctx, a.InputRef)
	if err != nil {
		return request, err
	}
	request.Output, err = tx.ReadArtifact(ctx, a.OutputRef)
	if err != nil {
		return request, err
	}
	if a.RawOutputRef != "" {
		request.RawOutput, err = tx.ReadArtifact(ctx, a.RawOutputRef)
		if err != nil {
			return request, err
		}
	}
	request.Transcript, err = tx.ReadArtifact(ctx, a.TranscriptRef)
	return request, err
}

func (d *FinalizationDriver) beginRuntime(ctx context.Context, run domain.RunID, id string) (cleanupGrant, bool, error) {
	var grant cleanupGrant
	var taken bool
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadRun(ctx, run)
		if err != nil {
			return err
		}
		if !current.Status.Terminal() {
			return domain.ErrConflict
		}
		f, err := tx.ReadFinalization(ctx, run)
		if err != nil {
			return err
		}
		parent, err := tx.ReadEffect(ctx, f.EffectID)
		if err != nil {
			return err
		}
		now := d.service.now().UTC().UnixMilli()
		if parent.State != "executing" || now >= parent.ManagementDeadline {
			return nil
		}
		r, err := tx.ReadResource(ctx, id)
		if err != nil {
			return err
		}
		if r.OwnerRunID != run || (r.State != "present" && r.State != "unknown" && r.State != "retiring") {
			return domain.ErrConflict
		}
		request, err := runtimeCleanup(ctx, tx, r)
		if err != nil {
			return err
		}
		key := cleanupKey(id)
		e, err := tx.ReadEffectByKey(ctx, key)
		if errors.Is(err, domain.ErrNotFound) {
			if r.State == "retiring" {
				return domain.ErrConflict
			}
			r.State = "retiring"
			if err := tx.CASResource(ctx, r, r.Version); err != nil {
				return err
			}
			r.Version++
			raw, err := domain.EncodeStrict(cleanupPayload{ResourceID: r.ID, Version: r.Version})
			if err != nil {
				return err
			}
			e = domain.Effect{ID: domain.EffectID(key), RunID: run, AttemptID: request.Attempt.ID, Kind: "cleanup_runtime", Key: key, State: "pending", Payload: string(raw), CreatedAt: now}
			if err := tx.InsertEffect(ctx, e); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if !claimableCleanup(e, now) {
			return nil
		}
		if err := matchCleanup(e, r); err != nil {
			return err
		}
		previous := e.State
		if e.ManagementDeadline == 0 {
			e.ManagementDeadline = min(parent.ManagementDeadline, now+30000)
		}
		e.State = "executing"
		e.ExecutionTries++
		e.NextEligibleAt = 0
		if err := tx.WriteManagedEffect(ctx, e, previous); err != nil {
			return err
		}
		request.Resource = r
		grant = cleanupGrant{effect: e, request: request}
		taken = true
		return nil
	})
	return grant, taken, err
}
func matchCleanup(e domain.Effect, r domain.Resource) error {
	var p cleanupPayload
	if err := domain.DecodeStrict([]byte(e.Payload), &p); err != nil {
		return err
	}
	if p.ResourceID != r.ID || p.Version != r.Version || e.Key != cleanupKey(r.ID) || e.Kind != "cleanup_runtime" || e.AttemptID != cleanupAttempt(r) || e.RunID != r.OwnerRunID || r.State != "retiring" {
		return domain.ErrConflict
	}
	return nil
}
func (d *FinalizationDriver) verifyRuntime(ctx context.Context, r domain.RuntimeCleanup) error {
	if r.Resource.Kind == "check_capture" {
		return d.service.verifyEvidence(ctx, r.Output)
	}
	if d.service.inputs == nil {
		return domain.ErrUnsupported
	}
	if err := d.service.inputs.Verify(ctx, r.Input); err != nil {
		return err
	}
	if r.Attempt.RawOutputRef != "" {
		if r.RawOutput.ID != r.Attempt.RawOutputRef {
			return domain.ErrConflict
		}
		if err := d.service.verifyEvidence(ctx, r.RawOutput); err != nil {
			return err
		}
	}
	return d.service.verifyEvidence(ctx, r.Output, r.Transcript)
}
func (d *FinalizationDriver) recordRuntime(ctx context.Context, grant cleanupGrant, callErr error) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, grant.effect.ID)
		if err != nil {
			return err
		}
		if e.State != "executing" || e.ExecutionTries != grant.effect.ExecutionTries || e.Payload != grant.effect.Payload {
			return domain.ErrConflict
		}
		r, err := tx.ReadResource(ctx, grant.request.Resource.ID)
		if err != nil {
			return err
		}
		if err := matchCleanup(e, r); err != nil {
			return err
		}
		if callErr == nil {
			r.State = "removed"
			if err := tx.CASResource(ctx, r, r.Version); err != nil {
				return err
			}
			e.State = "succeeded"
			e.NextEligibleAt = 0
		} else {
			var p cleanupPayload
			if err := domain.DecodeStrict([]byte(e.Payload), &p); err != nil {
				return err
			}
			p.LastError = fmt.Sprintf("%.512s", callErr.Error())
			raw, err := domain.EncodeStrict(p)
			if err != nil {
				return err
			}
			e.Payload = string(raw)
			e.State = "failed"
			e.NextEligibleAt = d.service.now().UTC().UnixMilli() + 1000
		}
		return tx.WriteManagedEffect(ctx, e, "executing")
	})
}

// Recover is called once by the singleton's startup reconciliation, before
// dispatch. It only observes interrupted deletions; it never spends a new try.
func (d *FinalizationDriver) Recover(ctx context.Context, id domain.RunID) error {
	resources, err := d.service.store.Resources(ctx, id)
	if err != nil {
		return err
	}
	for _, r := range resources {
		if r.Kind == "worktree" && r.State == "retiring" {
			if err := d.recoverWorktree(ctx, id, r); err != nil {
				return err
			}
			if err := d.recoverBranch(ctx, id, r); err != nil {
				return err
			}
			continue
		}
		if (r.Kind != "local_execution" && r.Kind != "check_capture") || r.State != "retiring" {
			continue
		}
		var grant cleanupGrant
		err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
			run, err := tx.ReadRun(ctx, id)
			if err != nil {
				return err
			}
			if !run.Status.Terminal() {
				return domain.ErrConflict
			}
			e, err := tx.ReadEffectByKey(ctx, cleanupKey(r.ID))
			if err != nil {
				return err
			}
			if e.State != "executing" {
				return nil
			}
			current, err := tx.ReadResource(ctx, r.ID)
			if err != nil {
				return err
			}
			if err := matchCleanup(e, current); err != nil {
				return err
			}
			request, err := runtimeCleanup(ctx, tx, current)
			if err != nil {
				return err
			}
			grant = cleanupGrant{effect: e, request: request}
			return nil
		})
		if err != nil {
			return err
		}
		if grant.effect.ID == "" {
			continue
		}
		work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 10*time.Second)
		callErr := d.verifyRuntime(work, grant.request)
		if callErr == nil {
			if d.runtime == nil {
				callErr = domain.ErrUnsupported
			} else {
				callErr = d.runtime.ObserveRuntimeRemoved(work, grant.request)
			}
		}
		cancel()
		record, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
		err = d.recordRuntime(record, grant, callErr)
		done()
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *FinalizationDriver) refresh(ctx context.Context, id domain.RunID) (domain.Finalization, error) {
	resources, err := d.service.store.Resources(ctx, id)
	if err != nil {
		return domain.Finalization{}, err
	}
	var final domain.Finalization
	err = d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		f, err := tx.ReadFinalization(ctx, id)
		if err != nil {
			return err
		}
		parent, err := tx.ReadEffect(ctx, f.EffectID)
		if err != nil {
			return err
		}
		now := d.service.now().UTC().UnixMilli()
		complete, running := true, false
		var blockers []string
		var next int64
		for _, snapshot := range resources {
			r, err := tx.ReadResource(ctx, snapshot.ID)
			if err != nil {
				return err
			}
			if r.State == "removed" {
				continue
			}
			complete = false
			active, eligible, reason, err := resourceCleanupProgress(ctx, tx, r, parent, now)
			if err != nil {
				return err
			}
			running = running || active
			if eligible > 0 && (next == 0 || eligible < next) {
				next = eligible
			}
			if reason != "" {
				blockers = append(blockers, r.ID+":"+reason)
			}
		}
		updated := f
		updated.Status = "blocked"
		updated.NextEligibleAt = next
		updated.Blocker = strings.Join(blockers, ";")
		if complete {
			updated.Status = "complete"
			updated.Blocker = ""
			updated.CompletedAt = now
			updated.NextEligibleAt = 0
		} else if running {
			updated.Status = "running"
		}
		if f.Status == updated.Status && f.Blocker == updated.Blocker && f.NextEligibleAt == updated.NextEligibleAt {
			final = f
			return nil
		}
		if complete {
			if err := tx.SetEffectState(ctx, parent.ID, "executing", "succeeded"); err != nil {
				return err
			}
		}
		if err := tx.CASFinalization(ctx, updated, f.Version); err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "finalization." + updated.Status, EntityID: string(parent.ID), Payload: updated.Blocker, CreatedAt: now}); err != nil {
			return err
		}
		updated.Version++
		final = updated
		return nil
	})
	return final, err
}

func claimableCleanup(e domain.Effect, now int64) bool {
	return (e.State == "pending" || e.State == "failed") && e.ExecutionTries < e.CleanupAttemptLimit() && e.NextEligibleAt <= now && (e.ManagementDeadline == 0 || now < e.ManagementDeadline)
}
func resourceCleanupProgress(ctx context.Context, tx ports.StateTx, r domain.Resource, parent domain.Effect, now int64) (bool, int64, string, error) {
	if r.Kind == "worktree" {
		return worktreeFinalizationProgress(ctx, tx, r, parent, now)
	}
	if r.Kind != "local_execution" && r.Kind != "check_capture" {
		return false, 0, "unsupported_resource", nil
	}
	e, err := tx.ReadEffectByKey(ctx, cleanupKey(r.ID))
	if errors.Is(err, domain.ErrNotFound) {
		return false, 0, "cleanup_not_started", nil
	}
	if err != nil {
		return false, 0, "", err
	}
	if e.State == "executing" {
		if now >= parent.ManagementDeadline || (e.ManagementDeadline > 0 && now >= e.ManagementDeadline) {
			return false, 0, "cleanup_recovery_required", nil
		}
		return true, 0, "", nil
	}
	if e.State == "failed" && e.ExecutionTries < e.CleanupAttemptLimit() && now < e.ManagementDeadline && now < parent.ManagementDeadline {
		return true, e.NextEligibleAt, "", nil
	}
	return false, 0, "cleanup_blocked", nil
}
