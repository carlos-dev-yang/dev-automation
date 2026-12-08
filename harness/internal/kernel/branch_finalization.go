package kernel

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type branchCleanupPayload struct {
	Preservation worktreeCleanupPayload `json:"preservation"`
	Request      domain.BranchRemoval   `json:"request"`
}

func removeBranchKey(resource string) string { return "remove_branch:" + resource }
func WithBranchRemoval(b ports.BranchRemover) FinalizationOption {
	return func(d *FinalizationDriver) { d.branch = b }
}

func confirmedLocalIntegration(ctx context.Context, tx ports.StateTx, r domain.Resource, tip string) (domain.LocalIntegration, error) {
	i, _, err := readLocalIntegration(ctx, tx, r.OwnerRunID)
	if err != nil {
		return i, err
	}
	if i.Status != "succeeded" || i.ResultingOID != tip || i.Command.CandidateOID != tip || i.Project.RepoPath != r.Worktree.RepoPath || i.Project.CommonDir != r.Worktree.CommonDir || i.Project.StableRef == r.Worktree.Branch {
		return i, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, i.Candidate.StepID)
	if err != nil {
		return i, err
	}
	if !reflect.DeepEqual(candidate, i.Candidate) {
		return i, domain.ErrConflict
	}
	return i, nil
}

// Local and remote confirmation have distinct proofs. Never manufacture a
// local integration record to make a remote merge pass local ancestry checks.
func confirmedBranchIntegration(ctx context.Context, tx ports.StateTx, r domain.Resource, tip string) (domain.BranchRemoval, error) {
	request := domain.BranchRemoval{Resource: r, ExpectedTip: tip}
	local, err := confirmedLocalIntegration(ctx, tx, r, tip)
	if err == nil {
		request.Integration = local
		return request, nil
	}
	if !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrConflict) {
		return request, err
	}
	remote, err := readConfirmedRemoteMerge(ctx, tx, r.OwnerRunID)
	if err != nil {
		return request, err
	}
	if remote.Link.Candidate.Target.Commit.OID != tip || remote.Project.RepoPath != r.Worktree.RepoPath || remote.Project.CommonDir != r.Worktree.CommonDir || remote.Project.StableRef == r.Worktree.Branch {
		return request, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, remote.Link.Candidate.StepID)
	if err != nil {
		return request, err
	}
	if !reflect.DeepEqual(candidate, remote.Link.Candidate) {
		return request, domain.ErrConflict
	}
	request.RemoteIntegration = &remote
	return request, nil
}

func (d *FinalizationDriver) advanceBranch(ctx context.Context, id domain.RunID, r domain.Resource) error {
	e, p, taken, err := d.beginBranch(ctx, id, r.ID)
	if err != nil || !taken {
		return err
	}
	work, cancel := context.WithDeadline(lifecycle.Detach(ctx), time.UnixMilli(e.ManagementDeadline))
	callErr := d.verifyPreservation(work, p.Preservation.Request, p.Preservation.Result)
	if callErr == nil {
		if d.branch == nil {
			callErr = domain.ErrUnsupported
		} else {
			callErr = d.branch.RemoveBranch(work, e.Key, p.Request)
		}
	}
	cancel()
	record, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	return errors.Join(callErr, d.recordBranch(record, e, p, callErr))
}
func (d *FinalizationDriver) beginBranch(ctx context.Context, id domain.RunID, resource string) (domain.Effect, branchCleanupPayload, bool, error) {
	var e domain.Effect
	var p branchCleanupPayload
	taken := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Status != domain.RunDone {
			return nil
		}
		f, err := tx.ReadFinalization(ctx, id)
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
		r, err := tx.ReadResource(ctx, resource)
		if err != nil {
			return err
		}
		if r.OwnerRunID != id {
			return domain.ErrConflict
		}
		if r.State == "removed" {
			return nil
		}
		removal, err := tx.ReadEffectByKey(ctx, removeWorktreeKey(resource))
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if removal.State != "succeeded" {
			return nil
		}
		var preserved worktreeCleanupPayload
		if err := domain.DecodeStrict([]byte(removal.Payload), &preserved); err != nil {
			return err
		}
		if err := matchWorktreeCleanup(removal, preserved, r); err != nil {
			return err
		}
		w, err := tx.ReadWorkspace(ctx, r.WorkspaceID)
		if err != nil {
			return err
		}
		if w.Lifecycle != "removed" || w.CreatedForRunID != id || w.Generation != preserved.Generation {
			return domain.ErrConflict
		}
		request, err := confirmedBranchIntegration(ctx, tx, r, preserved.Request.ExpectedTip)
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrConflict) {
			return nil
		}
		if err != nil {
			return err
		}
		e, p, err = branchRemovalEffect(ctx, tx, id, r, preserved, request, now)
		if err != nil {
			return err
		}
		if !claimableCleanup(e, now) {
			return nil
		}
		previous := e.State
		e.State = "executing"
		e.ExecutionTries++
		e.NextEligibleAt = 0
		if e.ManagementDeadline == 0 {
			e.ManagementDeadline = min(parent.ManagementDeadline, now+30000)
		}
		if err := tx.WriteManagedEffect(ctx, e, previous); err != nil {
			return err
		}
		taken = true
		return nil
	})
	return e, p, taken, err
}
func (d *FinalizationDriver) recordBranch(ctx context.Context, issued domain.Effect, p branchCleanupPayload, callErr error) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, issued.ID)
		if err != nil {
			return err
		}
		if e.Kind != "remove_branch" || e.State != "executing" || e.Payload != issued.Payload || e.ExecutionTries != issued.ExecutionTries {
			return domain.ErrConflict
		}
		r, err := tx.ReadResource(ctx, p.Request.Resource.ID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(r, p.Request.Resource) || r.OwnerRunID != e.RunID {
			return domain.ErrConflict
		}
		e.NextEligibleAt = d.service.now().UTC().UnixMilli() + 1000
		e.State = "failed"
		if callErr == nil {
			r.State = "removed"
			if err := tx.CASResource(ctx, r, r.Version); err != nil {
				return err
			}
			e.State = "succeeded"
			e.NextEligibleAt = 0
		}
		return tx.WriteManagedEffect(ctx, e, "executing")
	})
}
func (d *FinalizationDriver) recoverBranch(ctx context.Context, id domain.RunID, r domain.Resource) error {
	var e domain.Effect
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		e, err = tx.ReadEffectByKey(ctx, removeBranchKey(r.ID))
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if e.State != "executing" {
		return nil
	}
	var p branchCleanupPayload
	if err := domain.DecodeStrict([]byte(e.Payload), &p); err != nil {
		return err
	}
	if e.Kind != "remove_branch" || e.RunID != id || p.Request.Resource.OwnerRunID != id || e.Key != removeBranchKey(r.ID) {
		return domain.ErrConflict
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 10*time.Second)
	callErr := d.verifyPreservation(work, p.Preservation.Request, p.Preservation.Result)
	if callErr == nil {
		if d.branch == nil {
			callErr = domain.ErrUnsupported
		} else {
			callErr = d.branch.ObserveBranchRemoved(work, e.Key, p.Request)
		}
	}
	cancel()
	record, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	return d.recordBranch(record, e, p, callErr)
}
func branchCleanupProgress(ctx context.Context, tx ports.StateTx, r domain.Resource, tip string, parent domain.Effect, now int64) (bool, int64, string, error) {
	if _, err := confirmedBranchIntegration(ctx, tx, r, tip); err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrConflict) {
			return false, 0, "awaiting_integration", nil
		}
		return false, 0, "", err
	}
	e, err := tx.ReadEffectByKey(ctx, removeBranchKey(r.ID))
	if errors.Is(err, domain.ErrNotFound) {
		if now >= parent.ManagementDeadline {
			return false, 0, "cleanup_deadline_exhausted", nil
		}
		return true, 0, "", nil
	}
	if err != nil {
		return false, 0, "", err
	}
	if e.State == "executing" {
		if now >= e.ManagementDeadline {
			return false, 0, "cleanup_recovery_required", nil
		}
		return true, 0, "", nil
	}
	if now < parent.ManagementDeadline && (e.State == "pending" || e.State == "failed") && e.ExecutionTries < e.CleanupAttemptLimit() && (e.ManagementDeadline == 0 || now < e.ManagementDeadline) {
		return true, e.NextEligibleAt, "", nil
	}
	return false, 0, "cleanup_blocked", nil
}

func branchRemovalEffect(ctx context.Context, tx ports.StateTx, id domain.RunID, r domain.Resource, preserved worktreeCleanupPayload, request domain.BranchRemoval, now int64) (domain.Effect, branchCleanupPayload, error) {
	var e domain.Effect
	var p branchCleanupPayload
	var err error
	resource := r.ID
	e, err = tx.ReadEffectByKey(ctx, removeBranchKey(resource))
	if errors.Is(err, domain.ErrNotFound) {
		p = branchCleanupPayload{Preservation: preserved, Request: request}
		raw, err := domain.EncodeStrict(p)
		if err != nil {
			return e, p, err
		}
		key := removeBranchKey(resource)
		e = domain.Effect{ID: domain.EffectID(key), RunID: id, Kind: "remove_branch", Key: key, State: "pending", Payload: string(raw), CreatedAt: now}
		if err := tx.InsertEffect(ctx, e); err != nil {
			return e, p, err
		}
	} else if err != nil {
		return e, p, err
	} else {
		if err := domain.DecodeStrict([]byte(e.Payload), &p); err != nil {
			return e, p, err
		}
		if !reflect.DeepEqual(p.Request, request) {
			return e, p, domain.ErrConflict
		}
	}

	return e, p, nil
}
